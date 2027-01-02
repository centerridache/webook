package feed

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/IBM/sarama"
	"github.com/webook-project/webook/webook/internal/repository/cache"
)

const (
	TopicArticleFeedEvent = "article_feed_event"
	TopicGeneralFeedEvent = "feed_event"

	EventTypeArticle = "article_event"
	EventTypeLike    = "like_event"
	EventTypeFollow  = "follow_event"
	EventTypeComment = "comment_event"

	maxCommentSnippetRunes = 60
)

type ArticleFeedEvent struct {
	Uid   int64  `json:"uid"`
	Aid   int64  `json:"aid"`
	Title string `json:"title,omitempty"`
}

type GeneralFeedEvent struct {
	Type     string            `json:"type"`
	Metadata map[string]string `json:"metadata"`
}

type Producer interface {
	ProduceArticlePublished(ctx context.Context, uid, aid int64, title string) error
	ProduceArticleLiked(ctx context.Context, liker, authorId, aid int64, title string) error
	ProduceUserFollowed(ctx context.Context, follower, followee int64) error
	ProduceArticleCommented(ctx context.Context, commenter, recipientId, aid int64, title, snippet string, isReply bool) error
}

type KafkaFeedProducer struct {
	producer    sarama.SyncProducer
	unreadStore cache.NoticeUnreadStore
}

func NewKafkaFeedProducer(pc sarama.SyncProducer) Producer {
	return &KafkaFeedProducer{producer: pc}
}

func NewKafkaFeedProducerWithUnread(pc sarama.SyncProducer, unreadStore cache.NoticeUnreadStore) Producer {
	return &KafkaFeedProducer{
		producer:    pc,
		unreadStore: unreadStore,
	}
}

func (k *KafkaFeedProducer) SetUnreadStore(store cache.NoticeUnreadStore) {
	k.unreadStore = store
}

func (k *KafkaFeedProducer) ProduceArticlePublished(ctx context.Context, uid, aid int64, title string) error {
	if k.producer == nil || uid <= 0 || aid <= 0 {
		return nil
	}
	data, err := json.Marshal(ArticleFeedEvent{
		Uid:   uid,
		Aid:   aid,
		Title: title,
	})
	if err != nil {
		return err
	}
	_, _, err = k.producer.SendMessage(&sarama.ProducerMessage{
		Topic: TopicArticleFeedEvent,
		Value: sarama.ByteEncoder(data),
	})
	return err
}

func (k *KafkaFeedProducer) ProduceArticleLiked(ctx context.Context, liker, authorId, aid int64, title string) error {
	if k.producer == nil || liker <= 0 || authorId <= 0 || liker == authorId {
		return nil
	}
	meta := map[string]string{
		"liked": strconv.FormatInt(authorId, 10),
		"liker": strconv.FormatInt(liker, 10),
		"bizId": strconv.FormatInt(aid, 10),
		"biz":   "article",
	}
	if title != "" {
		meta["title"] = title
	}
	if err := k.sendGeneral(EventTypeLike, meta); err != nil {
		return err
	}
	k.incrUnread(ctx, authorId)
	return nil
}

func (k *KafkaFeedProducer) ProduceUserFollowed(ctx context.Context, follower, followee int64) error {
	if k.producer == nil || follower <= 0 || followee <= 0 || follower == followee {
		return nil
	}
	err := k.sendGeneral(EventTypeFollow, map[string]string{
		"follower": strconv.FormatInt(follower, 10),
		"followee": strconv.FormatInt(followee, 10),
	})
	if err != nil {
		return err
	}
	k.incrUnread(ctx, followee)
	return nil
}

func (k *KafkaFeedProducer) ProduceArticleCommented(ctx context.Context, commenter, recipientId, aid int64, title, snippet string, isReply bool) error {
	if k.producer == nil || commenter <= 0 || recipientId <= 0 || commenter == recipientId {
		return nil
	}
	meta := map[string]string{
		"recipient": strconv.FormatInt(recipientId, 10),
		"commenter": strconv.FormatInt(commenter, 10),
		"bizId":     strconv.FormatInt(aid, 10),
		"biz":       "article",
		"snippet":   truncateSnippet(snippet, maxCommentSnippetRunes),
		"is_reply":  strconv.FormatBool(isReply),
	}
	if title != "" {
		meta["title"] = title
	}
	if err := k.sendGeneral(EventTypeComment, meta); err != nil {
		return err
	}
	k.incrUnread(ctx, recipientId)
	return nil
}

func (k *KafkaFeedProducer) incrUnread(ctx context.Context, uid int64) {
	if k.unreadStore == nil || uid <= 0 {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	_ = k.unreadStore.Incr(ctx, uid)
}

func truncateSnippet(s string, maxRunes int) string {
	s = strings.TrimSpace(s)
	if maxRunes <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	if maxRunes <= 3 {
		return string(runes[:maxRunes])
	}
	return string(runes[:maxRunes-3]) + "..."
}

func (k *KafkaFeedProducer) sendGeneral(typ string, meta map[string]string) error {
	data, err := json.Marshal(GeneralFeedEvent{
		Type:     typ,
		Metadata: meta,
	})
	if err != nil {
		return err
	}
	_, _, err = k.producer.SendMessage(&sarama.ProducerMessage{
		Topic: TopicGeneralFeedEvent,
		Value: sarama.ByteEncoder(data),
	})
	return err
}
