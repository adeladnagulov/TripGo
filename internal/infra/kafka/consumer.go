package kafka

import (
	"fmt"
	"strings"

	"github.com/adeladnagulov/TripGo/internal/config"
	"github.com/twmb/franz-go/pkg/kgo"
)

func NewCommandConsumer(cfg *config.Config) (*kgo.Client, error) {
	brokers := strings.Split(cfg.BrokerBrokers, ",")

	for i := range brokers {
		brokers[i] = strings.TrimSpace(brokers[i])
		if brokers[i] == "" {
			return nil, fmt.Errorf("empty kafka broker address")
		}
	}

	if cfg.ConsumerGroup == "" {
		return nil, fmt.Errorf("consumer group is required")
	}

	if cfg.TripCommandsTopic == "" {
		return nil, fmt.Errorf("commands topic is required")
	}

	return kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.ConsumerGroup(cfg.ConsumerGroup),
		kgo.ConsumeTopics(cfg.TripCommandsTopic),
		kgo.DisableAutoCommit(),
		kgo.BlockRebalanceOnPoll(),
	)
}
