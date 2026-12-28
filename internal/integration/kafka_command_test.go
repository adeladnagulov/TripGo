//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"

	"github.com/adeladnagulov/TripGo/internal/config"
	"github.com/adeladnagulov/TripGo/internal/consumer/tripcommands"
	"github.com/adeladnagulov/TripGo/internal/infra/kafka"
	"github.com/adeladnagulov/TripGo/internal/infra/postgres"
	txManager "github.com/adeladnagulov/TripGo/internal/infra/postgres/transaction"
	"github.com/adeladnagulov/TripGo/internal/repository/processedcommands"
	"github.com/adeladnagulov/TripGo/internal/repository/trip"
	"github.com/adeladnagulov/TripGo/internal/usecase/trip/create"
	"github.com/adeladnagulov/TripGo/internal/usecase/trip/createcommand"
)

type recordingMetrics struct {
	delegate tripcommands.Metrics
	results  chan string
}

func (m *recordingMetrics) RecordConsumed(result string) {
	m.delegate.RecordConsumed(result)
	m.results <- result
}

func TestConsumerCreatesTripAndDeduplicates(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()

	cfg, brokers := loadIntegrationConfig(t)
	commandTopic, dlqTopic := createIntegrationTopics(t, ctx, brokers)

	cfg.TripCommandsTopic = commandTopic
	cfg.TripCommandsDLQTopic = dlqTopic
	cfg.ConsumerGroup = "trip-service-it-" + strings.ReplaceAll(uuid.NewString(), "-", "")
	cfg.ConsumerMaxParallelPartitions = 1
	cfg.ConsumerPollRecords = 10

	db := connectIntegrationDB(t, ctx, cfg)

	meterProvider := sdkmetric.NewMeterProvider()
	defer meterProvider.Shutdown(context.Background())

	meter := meterProvider.Meter("tripgo-integration-test")
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))

	resources := newIntegrationConsumer(t, cfg, db, meter, logger)
	run := startIntegrationConsumer(ctx, resources.consumer)

	t.Cleanup(func() {
		run.stop(t)
		resources.close()
	})

	commandID := uuid.New()
	registerTripCleanup(t, db, commandID)

	publishDuplicateCommand(t, ctx, brokers, commandTopic, commandID)

	gotResults := waitForCommandResults(t, ctx, run, resources.results.results)

	assertCommandResults(t, gotResults)
	assertCommandPersistedOnce(t, ctx, db, commandID)

	run.stop(t)
}

func loadIntegrationConfig(t *testing.T) (*config.Config, []string) {
	t.Helper()

	if os.Getenv("DATABASE_URL") == "" {
		t.Skip("set DATABASE_URL and BROKER_BROKERS by running tripgoctl connect first")
	}

	cfg, err := config.NewConfig()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}

	brokers := strings.Split(cfg.BrokerBrokers, ",")
	for i := range brokers {
		brokers[i] = strings.TrimSpace(brokers[i])
	}

	return cfg, brokers
}

func connectIntegrationDB(
	t *testing.T,
	ctx context.Context,
	cfg *config.Config,
) *postgres.DB {
	t.Helper()

	db, err := postgres.NewDB(ctx, cfg)
	if err != nil {
		t.Fatalf("connect PostgreSQL: %v", err)
	}

	return db
}

func createIntegrationTopics(
	t *testing.T,
	ctx context.Context,
	brokers []string,
) (string, string) {
	t.Helper()

	adminKafkaClient, err := kgo.NewClient(kgo.SeedBrokers(brokers...))
	if err != nil {
		t.Fatalf("create admin Kafka client: %v", err)
	}

	admin := kadm.NewClient(adminKafkaClient)

	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")
	commandTopic := "trip.commands.it." + suffix
	dlqTopic := commandTopic + ".dlq"

	createdTopics, err := admin.CreateTopics(ctx, 1, 1, nil, commandTopic, dlqTopic)
	if err != nil {
		t.Fatalf("create integration topics: %v", err)
	}

	if err := createdTopics.Error(); err != nil {
		t.Fatalf("create integration topics response: %v", err)
	}

	t.Cleanup(func() {
		_, _ = admin.DeleteTopics(context.Background(), commandTopic, dlqTopic)
		adminKafkaClient.Close()
	})

	return commandTopic, dlqTopic
}

type integrationConsumerResources struct {
	consumer *tripcommands.Consumer
	results  *recordingMetrics
	close    func()
}

func newIntegrationConsumer(
	t *testing.T,
	cfg *config.Config,
	db *postgres.DB,
	meter metric.Meter,
	logger *slog.Logger,
) *integrationConsumerResources {
	t.Helper()

	tripRepo := trip.NewTripRepository(
		db.Pool,
		cfg.DatabaseQueryTimeout,
	)

	tm := txManager.NewTransactionManager(
		db.Pool,
		cfg.DatabaseQueryTimeout,
	)

	createTrip := create.NewCreateUseCase(
		tripRepo,
		tm,
		logger,
		meter,
	)

	processedCommands := processedcommands.NewRepository(
		db.Pool,
		cfg.DatabaseQueryTimeout,
	)

	createCommand := createcommand.NewCreateCommandUseCase(
		processedCommands,
		createTrip,
		tm,
		logger,
		meter,
	)

	handler := tripcommands.NewHandler(createCommand)

	commandKafkaClient, err := kafka.NewCommandConsumer(cfg)
	if err != nil {
		t.Fatalf("create command consumer adapter: %v", err)
	}

	dlqPublisher, err := kafka.NewDLQPublisher(cfg)
	if err != nil {
		commandKafkaClient.Close()
		t.Fatalf("create DLQ publisher: %v", err)
	}

	commandMetrics, err := kafka.NewCommandMetrics(meter, commandKafkaClient)
	if err != nil {
		commandKafkaClient.Close()
		dlqPublisher.Close()
		t.Fatalf("create command metrics: %v", err)
	}

	results := &recordingMetrics{
		delegate: commandMetrics,
		results:  make(chan string, 4),
	}

	consumer, err := tripcommands.NewConsumer(
		commandKafkaClient,
		handler,
		dlqPublisher,
		results,
		logger,
		int64(cfg.ConsumerMaxParallelPartitions),
		cfg.ConsumerProcessTimeout,
		cfg.ConsumerPollRecords,
	)
	if err != nil {
		commandKafkaClient.Close()
		dlqPublisher.Close()
		t.Fatalf("create command consumer: %v", err)
	}

	return &integrationConsumerResources{
		consumer: consumer,
		results:  results,
		close: func() {
			commandKafkaClient.Close()
			dlqPublisher.Close()
		},
	}
}

func publishDuplicateCommand(
	t *testing.T,
	ctx context.Context,
	brokers []string,
	topic string,
	commandID uuid.UUID,
) {
	t.Helper()

	payload, err := json.Marshal(map[string]any{
		"command_id": commandID.String(),
		"user_id":    uuid.NewString(),
		"driver_id":  uuid.NewString(),
		"start_point": map[string]float64{
			"latitude":  59.9398,
			"longitude": 30.3146,
		},
		"end_point": map[string]float64{
			"latitude":  59.9290,
			"longitude": 30.3626,
		},
		"price":     int64(1450),
		"issued_at": time.Now().UTC().Format(time.RFC3339Nano),
	})
	if err != nil {
		t.Fatalf("marshal command: %v", err)
	}

	producer, err := kgo.NewClient(kgo.SeedBrokers(brokers...))
	if err != nil {
		t.Fatalf("create test producer: %v", err)
	}
	defer producer.Close()

	for i := 0; i < 2; i++ {
		record := &kgo.Record{
			Topic: topic,
			Key:   []byte(commandID.String()),
			Value: payload,
			Headers: []kgo.RecordHeader{
				{Key: "content-type", Value: []byte("application/json")},
			},
		}

		if err := producer.ProduceSync(ctx, record).FirstErr(); err != nil {
			t.Fatalf("produce command %d: %v", i+1, err)
		}
	}
}

type integrationConsumerRun struct {
	cancel context.CancelFunc
	done   chan struct{}
	err    error
}

func startIntegrationConsumer(
	ctx context.Context,
	consumer *tripcommands.Consumer,
) *integrationConsumerRun {
	consumerCtx, cancel := context.WithCancel(ctx)

	run := &integrationConsumerRun{
		cancel: cancel,
		done:   make(chan struct{}),
	}

	go func() {
		run.err = consumer.Run(consumerCtx)
		close(run.done)
	}()

	return run
}

func (r *integrationConsumerRun) stop(t *testing.T) {
	t.Helper()

	r.cancel()

	select {
	case <-r.done:
		if r.err != nil {
			t.Errorf("consumer shutdown: %v", r.err)
		}
	case <-time.After(5 * time.Second):
		t.Error("consumer did not stop during test cleanup")
	}
}

func waitForCommandResults(
	t *testing.T,
	ctx context.Context,
	run *integrationConsumerRun,
	results <-chan string,
) []string {
	t.Helper()

	got := make([]string, 0, 2)

	for len(got) < 2 {
		select {
		case result := <-results:
			got = append(got, result)

		case <-run.done:
			t.Fatalf(
				"consumer stopped before processing both records: %v",
				run.err,
			)

		case <-ctx.Done():
			t.Fatalf("timed out waiting for command results: %v", ctx.Err())
		}
	}

	return got
}

func assertCommandResults(t *testing.T, got []string) {
	t.Helper()

	if len(got) != 2 || got[0] != "ok" || got[1] != "duplicate" {
		t.Fatalf("unexpected processing results: got %v, want [ok duplicate]", got)
	}
}

func assertCommandPersistedOnce(
	t *testing.T,
	ctx context.Context,
	db *postgres.DB,
	commandID uuid.UUID,
) {
	t.Helper()

	var processedCount, tripCount int

	err := db.Pool.QueryRow(
		ctx,
		`
		SELECT
			COUNT(DISTINCT pc.command_id),
			COUNT(DISTINCT t.id)
		FROM processed_commands pc
		LEFT JOIN trips t ON t.id = pc.trip_id
		WHERE pc.command_id = $1
		`,
		commandID,
	).Scan(&processedCount, &tripCount)

	if err != nil {
		t.Fatalf("verify processed command: %v", err)
	}

	if processedCount != 1 || tripCount != 1 {
		t.Fatalf(
			"unexpected database state: processed commands=%d, trips=%d; want 1 and 1",
			processedCount,
			tripCount,
		)
	}
}

func registerTripCleanup(
	t *testing.T,
	db *postgres.DB,
	commandID uuid.UUID,
) {
	t.Helper()

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		_, err := db.Pool.Exec(
			ctx,
			`DELETE FROM trips WHERE id = (
				SELECT trip_id FROM processed_commands WHERE command_id = $1
			)`,
			commandID,
		)

		if err != nil {
			t.Errorf("cleanup integration trip: %v", err)
		}
	})
}
