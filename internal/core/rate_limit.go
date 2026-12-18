package core

import (
	"github.com/ajromen/LSM-KV-Engine/internal/enums"
	"github.com/ajromen/LSM-KV-Engine/internal/token_bucket"
	"github.com/ajromen/LSM-KV-Engine/pkg/apperr"
)

func (engine *Engine) persistTokenBucket() error {
	if engine.tokenBucket == nil {
		return nil
	}
	seqId := engine.seqGen.Next()
	serialized := engine.tokenBucket.Serialize()
	if err := engine.wal.Put([]byte(token_bucket.InternalKey), serialized, seqId, enums.OpTypePut); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "engine.persistTokenBucket", err)
	}
	if err := engine.lsm.Put([]byte(token_bucket.InternalKey), serialized, seqId, enums.OpTypePut); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "engine.persistTokenBucket", err)
	}
	return nil
}

func (engine *Engine) checkRateLimit() error {
	if engine.tokenBucket == nil || !engine.tokenBucket.IsEnabled() {
		return nil
	}
	if !engine.tokenBucket.TryConsume() {
		return apperr.New(apperr.CodeRateLimited, "engine.rateLimit", "rate limit exceeded: too many requests")
	}
	return engine.persistTokenBucket()
}
