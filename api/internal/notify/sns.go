// Package notify fans out review-queue events to external systems. The
// canonical transport is AWS SNS, which subscribers (email, Slack via
// Lambda, PagerDuty) can attach to without coupling them to this service.
package notify

import (
	"context"
	"encoding/json"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/sns"
	snstypes "github.com/aws/aws-sdk-go-v2/service/sns/types"
	"go.uber.org/zap"

	"github.com/AdItyAsIngh1800/solution-challenge/api/internal/async"
)

// NoopNotifier is the default when SNS is not configured. It satisfies
// async.Notifier and just logs.
type NoopNotifier struct {
	Logger *zap.Logger
}

func (n NoopNotifier) Notify(_ context.Context, ev async.ReviewNotification) {
	if n.Logger != nil {
		n.Logger.Debug("review notification (notifier disabled)",
			zap.String("review_id", ev.ReviewID),
			zap.String("verdict", ev.Verdict),
		)
	}
}

// SNSNotifier publishes review notifications to a single SNS topic. The
// downstream subscription policy (email, Slack via Lambda, etc.) is the
// platform's concern.
type SNSNotifier struct {
	logger   *zap.Logger
	client   *sns.Client
	topicARN string
}

// NewSNSNotifier loads default AWS credentials and constructs an SNS client.
// Callers should treat a non-nil error as "fall back to NoopNotifier".
func NewSNSNotifier(ctx context.Context, logger *zap.Logger, topicARN string) (*SNSNotifier, error) {
	cfg, err := awsconfig.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, err
	}
	return &SNSNotifier{
		logger:   logger,
		client:   sns.NewFromConfig(cfg),
		topicARN: topicARN,
	}, nil
}

func (s *SNSNotifier) Notify(ctx context.Context, ev async.ReviewNotification) {
	body, err := json.Marshal(ev)
	if err != nil {
		s.logger.Error("marshal review notification", zap.Error(err))
		return
	}
	_, err = s.client.Publish(ctx, &sns.PublishInput{
		TopicArn: aws.String(s.topicARN),
		Message:  aws.String(string(body)),
		MessageAttributes: map[string]snstypes.MessageAttributeValue{
			"verdict":     stringAttr(ev.Verdict),
			"pipeline_id": stringAttr(ev.PipelineID),
		},
	})
	if err != nil {
		s.logger.Error("sns publish failed",
			zap.String("review_id", ev.ReviewID),
			zap.Error(err),
		)
	}
}

func stringAttr(v string) snstypes.MessageAttributeValue {
	return snstypes.MessageAttributeValue{
		DataType:    aws.String("String"),
		StringValue: aws.String(v),
	}
}
