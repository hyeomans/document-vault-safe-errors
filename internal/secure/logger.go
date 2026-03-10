package secure

import (
	"context"
	"log/slog"
)

func LogError(ctx context.Context, logger *slog.Logger, err error, extra ...slog.Attr) {
	if logger == nil || err == nil {
		return
	}

	attrs := make([]any, 0, len(extra)+4)
	for _, attr := range extra {
		attrs = append(attrs, attr)
	}

	if safeErr, ok := As(err); ok {
		attrs = append(attrs,
			slog.String("error_code", safeErr.Code),
			slog.Int("status", safeErr.Status),
			slog.Any("metadata", safeErr.PublicMetadata()),
			slog.Any("cause", safeErr.Internal),
		)
		logger.ErrorContext(ctx, safeErr.UserMsg, attrs...)
		return
	}

	logger.ErrorContext(ctx, "unexpected internal error", append(attrs, slog.Any("cause", err))...)
}
