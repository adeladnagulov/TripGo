package container

import (
	"context"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/go-chi/chi/v5"
	"go.opentelemetry.io/otel/metric"
	metricnoop "go.opentelemetry.io/otel/metric/noop"

	"github.com/adeladnagulov/TripGo/api"
	"github.com/adeladnagulov/TripGo/internal/config"
	"github.com/adeladnagulov/TripGo/internal/consumer/tripcommands"
	"github.com/adeladnagulov/TripGo/internal/gateway/push"
	"github.com/adeladnagulov/TripGo/internal/grpc/grpcserver"
	"github.com/adeladnagulov/TripGo/internal/grpc/transport"
	gRPCCreate "github.com/adeladnagulov/TripGo/internal/grpc/trip/create"
	gRPCFinish "github.com/adeladnagulov/TripGo/internal/grpc/trip/finish"
	gRPCGet "github.com/adeladnagulov/TripGo/internal/grpc/trip/get"
	gRPCGetPoss "github.com/adeladnagulov/TripGo/internal/grpc/trip/get_positions"
	gRPCSavePos "github.com/adeladnagulov/TripGo/internal/grpc/trip/save_position"
	server "github.com/adeladnagulov/TripGo/internal/http"
	"github.com/adeladnagulov/TripGo/internal/http/health"
	"github.com/adeladnagulov/TripGo/internal/http/helper/response"
	"github.com/adeladnagulov/TripGo/internal/http/middleware"
	"github.com/adeladnagulov/TripGo/internal/http/trip/create"
	"github.com/adeladnagulov/TripGo/internal/http/trip/finish"
	"github.com/adeladnagulov/TripGo/internal/http/trip/get"
	getpositions "github.com/adeladnagulov/TripGo/internal/http/trip/get_positions"
	createposition "github.com/adeladnagulov/TripGo/internal/http/trip/save_position"
	"github.com/adeladnagulov/TripGo/internal/infra/kafka"
	"github.com/adeladnagulov/TripGo/internal/infra/postgres"
	txManager "github.com/adeladnagulov/TripGo/internal/infra/postgres/transaction"
	"github.com/adeladnagulov/TripGo/internal/infra/telemetry"
	processedcommands "github.com/adeladnagulov/TripGo/internal/repository/processedcommands"
	"github.com/adeladnagulov/TripGo/internal/repository/trip"
	createUsecase "github.com/adeladnagulov/TripGo/internal/usecase/trip/create"
	createCommandUsecase "github.com/adeladnagulov/TripGo/internal/usecase/trip/createcommand"
	finishUsecase "github.com/adeladnagulov/TripGo/internal/usecase/trip/finish"
	getUsecase "github.com/adeladnagulov/TripGo/internal/usecase/trip/get"
	getPositionsUsecase "github.com/adeladnagulov/TripGo/internal/usecase/trip/get_positions"
	savePositionUsecase "github.com/adeladnagulov/TripGo/internal/usecase/trip/save_position"
	currentlyinqueue "github.com/adeladnagulov/TripGo/internal/worker/positions/currently_in_queue"
	"github.com/adeladnagulov/TripGo/internal/worker/positions/metrics"
	"github.com/adeladnagulov/TripGo/internal/worker/positions/scanner"
	"github.com/adeladnagulov/TripGo/internal/worker/positions/ticker"
	workerpool "github.com/adeladnagulov/TripGo/internal/worker/positions/worker_pool"
)

type Container struct {
	srv           *http.Server
	grpcSrv       *transport.Server
	cfg           *config.Config
	db            *postgres.DB
	tracer        *telemetry.OTelProviders
	wp            *workerpool.WorkerPool
	scan          *scanner.Scanner
	gateWay       *push.Gateway
	eventProducer *kafka.Producer

	commandHandler *tripcommands.Handler
	commandMetrics *kafka.CommandMetrics
	lagProvider    *kafka.ConsumerLagProvider
	logger         *slog.Logger
}

func New(cfg *config.Config) (*Container, error) {
	if cfg == nil {
		return nil, errors.New("config is required")
	}

	var cleanupFns []func()
	initialized := false
	defer func() {
		if initialized {
			return
		}
		for i := len(cleanupFns) - 1; i >= 0; i-- {
			cleanupFns[i]()
		}
	}()

	connectCtx, cancel := context.WithTimeout(context.Background(), cfg.DatabaseConnectTimeout)
	defer cancel()

	provider, err := telemetry.NewOTel(connectCtx, cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to init tracer: %w", err)
	}
	cleanupFns = append(cleanupFns, func() {
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer shutdownCancel()
		provider.Shutdown(shutdownCtx)
	})

	logger := telemetry.NewLogger(config.ParseLodLevel(cfg.LogLevel))
	var meter metric.Meter
	if provider.Meter != nil {
		meter = provider.Meter.Meter(cfg.OtelServiceName)
	} else {
		logger.Warn("OpenTelemetry metrics exporter is unavailable; metrics are disabled")
		meter = metricnoop.NewMeterProvider().Meter(cfg.OtelServiceName)
	}
	scanMeter, err := metrics.NewScannerMetrics(meter)
	if err != nil {
		return nil, fmt.Errorf("failed create scanMeter: %v", err)
	}
	var wp *workerpool.WorkerPool
	poolMetr, err := metrics.NewPoolMetrics(
		meter,
		func() int { return wp.GetQueueSize() },
		func() int64 { return wp.GetActiveWorkers() },
	)
	if err != nil {
		return nil, fmt.Errorf("failed create poolMetrics: %v", err)
	}

	db, err := postgres.NewDB(connectCtx, cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to load storage: %w", err)
	}
	cleanupFns = append(cleanupFns, db.Close)

	tripRepo := trip.NewTripRepository(db.Pool, cfg.DatabaseQueryTimeout)
	tm := txManager.NewTransactionManager(db.Pool, cfg.DatabaseQueryTimeout)

	inQueue := currentlyinqueue.NewInQueue()
	gateWay, err := push.NewGateway(cfg, logger, meter)
	if err != nil {
		return nil, fmt.Errorf("failed to create push gateway: %w", err)
	}
	cleanupFns = append(cleanupFns, func() { _ = gateWay.Close() })
	wp = workerpool.NewWorkerPool(cfg.PositionQueueSize, inQueue, gateWay, cfg.PushRequestTimeout, cfg.PositionWorkers, logger, poolMetr)
	tick := ticker.NewRealTicker(cfg.PositionCheckInterval)
	scan := scanner.NewScanner(cfg.PositionCheckInterval, cfg.PositionStaleAfter, tripRepo, wp, inQueue, tick, logger, scanMeter, poolMetr)
	eventProducer, err := kafka.NewProducer(cfg, meter)
	if err != nil {
		return nil, fmt.Errorf("create kafka producer: %w", err)
	}
	cleanupFns = append(cleanupFns, eventProducer.Close)

	createUc := createUsecase.NewCreateUseCase(tripRepo, tm, logger, meter)
	finishUc := finishUsecase.NewFinishUseCase(tripRepo, tm, logger, meter, eventProducer)
	getUc := getUsecase.NewGetUseCase(tripRepo, logger)
	savePosUc := savePositionUsecase.NewSavePositionUseCase(tripRepo, tm, logger, inQueue, meter)
	getPossUc := getPositionsUsecase.NewGetUseCase(tripRepo, logger)

	createH := create.NewHandler(createUc)
	finishH := finish.NewHandler(finishUc)
	getH := get.NewHandler(getUc)
	healthH := health.NewHandler(db.Pool)
	createPosH := createposition.NewHandler(savePosUc)
	getPossH := getpositions.NewHandler(getPossUc)
	si := server.NewServerInterface(getH, createH, finishH, healthH, createPosH, getPossH)

	createGRPC := gRPCCreate.NewHandler(createUc)
	getGRPC := gRPCGet.NewHandler(getUc)
	finishGRPC := gRPCFinish.NewHandler(finishUc)
	savePosGRPC := gRPCSavePos.NewHandler(savePosUc)
	getPossGRPC := gRPCGetPoss.NewHandler(getPossUc)
	grpcSi := grpcserver.NewServer(createGRPC, getGRPC, finishGRPC, savePosGRPC, getPossGRPC)

	specPath := "contracts/openapi/trip-service.openapi.yaml"
	specData, err := os.ReadFile(specPath)
	if err != nil {
		return nil, fmt.Errorf("read OpenAPI spec %q: %w", specPath, err)
	}
	loader := openapi3.NewLoader()
	swagger, err := loader.LoadFromData(specData)
	if err != nil {
		return nil, fmt.Errorf("load OpenAPI spec: %w", err)
	}
	if err := swagger.Validate(loader.Context); err != nil {
		return nil, fmt.Errorf("validate OpenAPI spec: %w", err)
	}
	swagger.Servers = nil

	r := chi.NewRouter()
	openAPIRequestValidator, err := middleware.OpenAPIRequestValidator(swagger)
	if err != nil {
		return nil, fmt.Errorf("failed to init OpenAPI validator: %w", err)
	}
	r.Use(openAPIRequestValidator)
	r.Use(middleware.Recover(logger))
	r.Use(middleware.Logging(logger))
	api.HandlerWithOptions(si, api.ChiServerOptions{
		BaseRouter: r,
		Middlewares: []api.MiddlewareFunc{
			api.MiddlewareFunc(middleware.Tracing()),
			api.MiddlewareFunc(middleware.Metrics(meter)),
		},
		ErrorHandlerFunc: response.HandleAPIError,
	})

	srv := &http.Server{
		Addr:              cfg.HttpAddr,
		Handler:           r,
		ReadTimeout:       cfg.HttpReadTimeout,
		ReadHeaderTimeout: cfg.HttpReadHeaderTimeout,
		WriteTimeout:      cfg.HttpWriteTimeout,
		IdleTimeout:       cfg.HttpIdleTimeout,
	}

	// Kafka command processing pipeline.
	processedCommandsRepo := processedcommands.NewRepository(
		db.Pool,
		cfg.DatabaseQueryTimeout,
	)
	createCommandUc := createCommandUsecase.NewCreateCommandUseCase(
		processedCommandsRepo,
		createUc,
		tm,
		logger,
		meter,
	)
	commandHandler := tripcommands.NewHandler(createCommandUc)

	lagProvider := kafka.NewConsumerLagProvider()

	commandMetrics, err := kafka.NewCommandMetrics(meter, lagProvider)
	if err != nil {
		return nil, fmt.Errorf("create Kafka command metrics: %w", err)
	}

	grpcSrv, err := transport.New(cfg.GRPCAddr, grpcSi, logger, meter)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize grpc server: %w", err)
	}

	initialized = true
	return &Container{
		srv:            srv,
		grpcSrv:        grpcSrv,
		cfg:            cfg,
		db:             db,
		tracer:         provider,
		wp:             wp,
		scan:           scan,
		gateWay:        gateWay,
		eventProducer:  eventProducer,
		commandHandler: commandHandler,
		commandMetrics: commandMetrics,
		lagProvider:    lagProvider,
		logger:         logger,
	}, nil
}

func (c *Container) runKafkaConsumerOnce(ctx context.Context) error {
	if ctx.Err() != nil {
		return nil
	}

	commandKafkaClient, err := kafka.NewCommandConsumer(c.cfg)
	if err != nil {
		return fmt.Errorf("create Kafka command consumer: %w", err)
	}
	defer commandKafkaClient.Close()

	c.lagProvider.Set(commandKafkaClient)
	defer c.lagProvider.Set(nil)

	dlqPublisher, err := kafka.NewDLQPublisher(c.cfg)
	if err != nil {
		return fmt.Errorf("create Kafka DLQ publisher: %w", err)
	}
	defer dlqPublisher.Close()

	consumer, err := tripcommands.NewConsumer(
		commandKafkaClient,
		c.commandHandler,
		dlqPublisher,
		c.commandMetrics,
		c.logger,
		int64(c.cfg.ConsumerMaxParallelPartitions),
		c.cfg.ConsumerProcessTimeout,
		c.cfg.ConsumerPollRecords,
	)
	if err != nil {
		return fmt.Errorf("create trip command consumer: %w", err)
	}

	c.logger.Info("Kafka command consumer started",
		"group", c.cfg.ConsumerGroup,
		"topic", c.cfg.TripCommandsTopic,
	)

	return consumer.Run(ctx)
}

func (c *Container) runKafkaConsumer(ctx context.Context) {
	const (
		initialBackoff = time.Second
		maxBackoff     = 30 * time.Second
	)

	backoff := initialBackoff

	for ctx.Err() == nil {
		startedAt := time.Now()

		err := c.runKafkaConsumerOnce(ctx)

		if ctx.Err() != nil {
			return
		}

		if err == nil {
			err = errors.New("Kafka consumer stopped unexpectedly")
		}

		c.logger.Error(
			"Kafka command consumer stopped; will retry",
			"error", err,
			"retry_in", backoff,
		)

		if time.Since(startedAt) > 5*time.Minute {
			backoff = initialBackoff
		}

		timer := time.NewTimer(backoff)

		select {
		case <-ctx.Done():
			timer.Stop()
			return

		case <-timer.C:
		}

		backoff *= 2
		if backoff > maxBackoff {
			backoff = maxBackoff
		}
	}
}

func (c *Container) Run() {
	errCh := make(chan error, 2)
	go func() {
		log.Printf("Starting server on %s", c.srv.Addr)
		if err := c.srv.ListenAndServe(); err != nil {
			errCh <- err
		}
	}()

	go func() {
		if err := c.grpcSrv.Run(); err != nil {
			errCh <- fmt.Errorf("grpc server error: %w", err)
		}
	}()

	scannerCtx, scannerCancel := context.WithCancel(context.Background())
	defer scannerCancel()
	workerCtx, workerCancel := context.WithCancel(context.Background())
	defer workerCancel()

	c.wp.Start(workerCtx)

	scannerDone := make(chan struct{})
	go func() {
		defer close(scannerDone)
		c.scan.Run(scannerCtx)
	}()

	consumerCtx, consumerCancel := context.WithCancel(context.Background())
	consumerDone := make(chan struct{})

	go func() {
		defer close(consumerDone)
		c.runKafkaConsumer(consumerCtx)
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(quit)

	select {
	case <-quit:
		log.Println("shutting down gracefully")
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Printf("server or background worker failed: %v", err)
		}
	}

	consumerCancel()

	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)

		shutdownCtx, cancel := context.WithTimeout(context.Background(), c.cfg.ShutdownTimeout)
		defer cancel()

		shutdownErrCh := make(chan error, 2)
		go func() {
			log.Println("Shutting down HTTP server...")
			shutdownErrCh <- c.srv.Shutdown(shutdownCtx)
		}()
		go func() {
			log.Println("Shutting down gRPC server...")
			shutdownErrCh <- c.grpcSrv.Shutdown(shutdownCtx)
		}()

		for i := 0; i < 2; i++ {
			if err := <-shutdownErrCh; err != nil {
				log.Printf("Transport shutdown error: %v", err)
			}
		}

		c.eventProducer.Close()

		select {
		case <-consumerDone:
			log.Println("Kafka command consumer stopped")
		case <-shutdownCtx.Done():
			log.Printf("Kafka consumer shutdown deadline exceeded: %v", shutdownCtx.Err())
			<-consumerDone
		}

		scannerCancel()
		select {
		case <-scannerDone:
			log.Println("scanner stopped")
		case <-shutdownCtx.Done():
			log.Printf("scanner shutdown deadline exceeded: %v", shutdownCtx.Err())
		}

		if err := c.wp.Stop(shutdownCtx); err != nil {
			log.Printf("worker pool shutdown deadline exceeded: %v", err)
		}
		workerCancel()

		c.gateWay.Close()

		dbClosed := make(chan struct{})
		go func() {
			c.db.Close()
			close(dbClosed)
		}()

		select {
		case <-dbClosed:
		case <-shutdownCtx.Done():
			log.Printf("db.Close() deadline exceeded: %v", shutdownCtx.Err())
		}

		if c.tracer != nil {
			c.tracer.Shutdown(shutdownCtx)
		}
		log.Println("Internal shutdown finished")
	}()

	select {
	case <-shutdownDone:
		log.Println("Server exited gracefully")
	case <-time.After(c.cfg.ShutdownTimeout):
		log.Println("Overall shutdown budget exceeded, forcing exit")
		return
	}
}
