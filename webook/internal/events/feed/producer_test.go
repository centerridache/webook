package feed

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/IBM/sarama"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubSyncProducer struct {
	sarama.SyncProducer
	msgs []*sarama.ProducerMessage
	err  error
}

func (s *stubSyncProducer) SendMessage(msg *sarama.ProducerMessage) (int32, int64, error) {
	if s.err != nil {
		return 0, 0, s.err
	}
	s.msgs = append(s.msgs, msg)
	return 0, int64(len(s.msgs)), nil
}

type stubUnreadStore struct {
	incrUIDs []int64
	incrErr  error
}

func (s *stubUnreadStore) Incr(_ context.Context, uid int64) error {
	s.incrUIDs = append(s.incrUIDs, uid)
	return s.incrErr
}

func (s *stubUnreadStore) Get(_ context.Context, _ int64) (int64, error) { return 0, nil }
func (s *stubUnreadStore) Clear(_ context.Context, _ int64) error        { return nil }

func decodeGeneralEvent(t *testing.T, msg *sarama.ProducerMessage) GeneralFeedEvent {
	t.Helper()
	raw, err := msg.Value.Encode()
	require.NoError(t, err)
	var evt GeneralFeedEvent
	require.NoError(t, json.Unmarshal(raw, &evt))
	return evt
}

func TestKafkaFeedProducer_ProduceArticleCommented(t *testing.T) {
	ctx := context.Background()

	t.Run("truncates snippet safely by rune count and increments unread", func(t *testing.T) {
		sp := &stubSyncProducer{}
		unread := &stubUnreadStore{}
		p := NewKafkaFeedProducerWithUnread(sp, unread)

		longSnippet := "  " + strings.Repeat("评", 80) + "  "
		err := p.ProduceArticleCommented(ctx, 11, 22, 333, "Go 架构实战", longSnippet, true)
		require.NoError(t, err)

		require.Len(t, sp.msgs, 1)
		assert.Equal(t, TopicGeneralFeedEvent, sp.msgs[0].Topic)

		evt := decodeGeneralEvent(t, sp.msgs[0])
		assert.Equal(t, EventTypeComment, evt.Type)
		assert.Equal(t, "22", evt.Metadata["recipient"])
		assert.Equal(t, "11", evt.Metadata["commenter"])
		assert.Equal(t, "333", evt.Metadata["bizId"])
		assert.Equal(t, "article", evt.Metadata["biz"])
		assert.Equal(t, "Go 架构实战", evt.Metadata["title"])
		assert.Equal(t, "true", evt.Metadata["is_reply"])
		assert.True(t, strings.HasSuffix(evt.Metadata["snippet"], "..."))
		assert.LessOrEqual(t, utf8.RuneCountInString(evt.Metadata["snippet"]), maxCommentSnippetRunes)
		assert.Equal(t, strings.Repeat("评", 57)+"...", evt.Metadata["snippet"])

		assert.Equal(t, []int64{22}, unread.incrUIDs)
	})

	t.Run("exact 60 runes not truncated and isReply false", func(t *testing.T) {
		sp := &stubSyncProducer{}
		unread := &stubUnreadStore{}
		p := NewKafkaFeedProducerWithUnread(sp, unread)

		exact60 := strings.Repeat("赞", 60)
		err := p.ProduceArticleCommented(ctx, 11, 22, 333, "标题", exact60, false)
		require.NoError(t, err)
		require.Len(t, sp.msgs, 1)

		evt := decodeGeneralEvent(t, sp.msgs[0])
		assert.Equal(t, exact60, evt.Metadata["snippet"])
		assert.Equal(t, "false", evt.Metadata["is_reply"])
		assert.Equal(t, []int64{22}, unread.incrUIDs)
	})

	t.Run("skips self and invalid IDs without incrementing unread", func(t *testing.T) {
		sp := &stubSyncProducer{}
		unread := &stubUnreadStore{}
		p := NewKafkaFeedProducerWithUnread(sp, unread)

		require.NoError(t, p.ProduceArticleCommented(ctx, 11, 11, 333, "t", "hi", false))
		require.NoError(t, p.ProduceArticleCommented(ctx, 0, 22, 333, "t", "hi", false))
		require.NoError(t, p.ProduceArticleCommented(ctx, 11, -1, 333, "t", "hi", false))
		assert.Empty(t, sp.msgs)
		assert.Empty(t, unread.incrUIDs)
	})

	t.Run("unread store error is best-effort and non-fatal", func(t *testing.T) {
		sp := &stubSyncProducer{}
		unread := &stubUnreadStore{incrErr: errors.New("redis timeout")}
		p := NewKafkaFeedProducerWithUnread(sp, unread)

		require.NoError(t, p.ProduceArticleCommented(ctx, 11, 22, 333, "t", "hi", false))
		require.Len(t, sp.msgs, 1)
		assert.Equal(t, []int64{22}, unread.incrUIDs)
	})

	t.Run("kafka failure does not increment unread", func(t *testing.T) {
		sp := &stubSyncProducer{err: errors.New("broker unavailable")}
		unread := &stubUnreadStore{}
		p := NewKafkaFeedProducerWithUnread(sp, unread)

		require.Error(t, p.ProduceArticleCommented(ctx, 11, 22, 333, "t", "hi", false))
		assert.Empty(t, unread.incrUIDs)
	})
}

func TestKafkaFeedProducer_UnreadHooksOnLikeFollowPublish(t *testing.T) {
	ctx := context.Background()
	sp := &stubSyncProducer{}
	unread := &stubUnreadStore{}
	p := NewKafkaFeedProducer(sp)
	p.(*KafkaFeedProducer).SetUnreadStore(unread)

	// Like increments author unread
	require.NoError(t, p.ProduceArticleLiked(ctx, 1, 2, 100, "文章A"))
	// Self-like skipped
	require.NoError(t, p.ProduceArticleLiked(ctx, 2, 2, 100, "文章A"))
	// Follow increments followee unread
	require.NoError(t, p.ProduceUserFollowed(ctx, 1, 3))
	// Self-follow skipped
	require.NoError(t, p.ProduceUserFollowed(ctx, 3, 3))
	// Publish is NOT a notice, must not increment unread
	require.NoError(t, p.ProduceArticlePublished(ctx, 1, 100, "文章A"))

	assert.Equal(t, []int64{2, 3}, unread.incrUIDs)
	require.Len(t, sp.msgs, 3)
}
