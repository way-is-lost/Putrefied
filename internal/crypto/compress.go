package crypto

import (
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"

	"github.com/klauspost/compress/zstd"
)

const (
	// CodecZstd identifies Zstandard compression.
	CodecZstd = "zstd"
	// CodecGzip identifies gzip compression.
	CodecGzip = "gzip"
	// CodecNone stores payloads uncompressed.
	CodecNone = "none"
	// DefaultCodec is the default snapshot compression codec.
	DefaultCodec = CodecZstd

	// MaxDecompressedBytes caps snapshot decompression at 32 MiB.
	MaxDecompressedBytes int64 = 32 << 20

	minZstdDecoderMem uint64 = 8 << 20
)

var (
	// ErrDecompressLimit is returned when a decompressed payload exceeds maxBytes.
	ErrDecompressLimit = errors.New("decompressed payload exceeds size limit")
	// ErrUnsupportedCodec is returned when an unknown compression codec is requested.
	ErrUnsupportedCodec = errors.New("unsupported compression codec")
)

var zstdEncoder = func() *zstd.Encoder {
	enc, err := zstd.NewWriter(nil)
	if err != nil {
		panic(fmt.Sprintf("crypto: init zstd encoder: %v", err))
	}
	return enc
}()

// Compress compresses raw using the specified codec ("zstd", "gzip", or "none").
func Compress(codec string, raw []byte) ([]byte, error) {
	switch codec {
	case CodecZstd:
		return zstdEncoder.EncodeAll(raw, nil), nil
	case CodecGzip:
		var buf bytes.Buffer
		w := gzip.NewWriter(&buf)
		if _, err := w.Write(raw); err != nil {
			_ = w.Close()
			return nil, fmt.Errorf("gzip compress: %w", err)
		}
		if err := w.Close(); err != nil {
			return nil, fmt.Errorf("gzip close: %w", err)
		}
		return buf.Bytes(), nil
	case CodecNone:
		out := make([]byte, len(raw))
		copy(out, raw)
		return out, nil
	default:
		return nil, fmt.Errorf("%w: %q", ErrUnsupportedCodec, codec)
	}
}

// Decompress decompresses compressed using codec while enforcing maxBytes to
// guard against decompression bombs and corrupted payloads.
func Decompress(codec string, compressed []byte, maxBytes int64) ([]byte, error) {
	if maxBytes < 0 {
		return nil, fmt.Errorf("invalid maxBytes %d: must be non-negative", maxBytes)
	}

	switch codec {
	case CodecZstd:
		decoderMaxMem := max(uint64(maxBytes), minZstdDecoderMem)
		dec, err := zstd.NewReader(
			bytes.NewReader(compressed),
			zstd.WithDecoderConcurrency(1),
			zstd.WithDecoderMaxMemory(decoderMaxMem),
		)
		if err != nil {
			return nil, fmt.Errorf("zstd init decoder: %w", err)
		}
		defer dec.Close()

		out, err := readBounded(dec, maxBytes)
		if err != nil {
			if errors.Is(err, zstd.ErrDecoderSizeExceeded) || errors.Is(err, zstd.ErrWindowSizeExceeded) {
				return nil, fmt.Errorf("%w: %v", ErrDecompressLimit, err)
			}
			return nil, err
		}
		return out, nil

	case CodecGzip:
		r, err := gzip.NewReader(bytes.NewReader(compressed))
		if err != nil {
			return nil, fmt.Errorf("gzip init reader: %w", err)
		}
		defer func() { _ = r.Close() }()
		return readBounded(r, maxBytes)

	case CodecNone:
		if int64(len(compressed)) > maxBytes {
			return nil, fmt.Errorf("%w: %d bytes > limit %d", ErrDecompressLimit, len(compressed), maxBytes)
		}
		out := make([]byte, len(compressed))
		copy(out, compressed)
		return out, nil

	default:
		return nil, fmt.Errorf("%w: %q", ErrUnsupportedCodec, codec)
	}
}

func readBounded(r io.Reader, maxBytes int64) ([]byte, error) {
	out, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(out)) > maxBytes {
		return nil, fmt.Errorf("%w: exceeded %d bytes", ErrDecompressLimit, maxBytes)
	}
	return out, nil
}
