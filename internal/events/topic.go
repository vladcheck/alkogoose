package events

import (
	"context"
	"fmt"
	"time"

	"github.com/segmentio/kafka-go"
)

// EnsureTopic creates the topic when missing (single-partition, RF=1 for the
// single-node KRaft broker). It must run before the consumer starts: a group
// that joins while the topic does not exist may never be assigned the
// partitions created later, so depending on broker auto-creation alone can
// leave the consumer deaf until restart. Failure is returned so the caller
// can log and continue (the producer auto-creates on first publish).
func EnsureTopic(
	ctx context.Context,
	brokers []string,
	topic string,
	partitions, replication int,
) error {
	if len(brokers) == 0 {
		return ErrNoBrokers
	}
	dialCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	conn, err := kafka.DialContext(dialCtx, "tcp", brokers[0])
	if err != nil {
		return fmt.Errorf("events: dial %s: %w", brokers[0], err)
	}
	defer conn.Close()
	existing, err := conn.ReadPartitions()
	if err != nil {
		return fmt.Errorf("events: read partitions: %w", err)
	}
	for _, p := range existing {
		if p.Topic == topic {
			return nil
		}
	}
	err = conn.CreateTopics(kafka.TopicConfig{
		Topic:              topic,
		NumPartitions:      partitions,
		ReplicationFactor:  replication,
		ReplicaAssignments: nil,
		ConfigEntries:      nil,
	})
	if err != nil {
		return fmt.Errorf("events: create topic %s: %w", topic, err)
	}

	return nil
}
