package hdrhistogram

import (
	"bytes"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestHistogramLogWriter_empty(t *testing.T) {
	var b bytes.Buffer
	writer := NewHistogramLogWriter(&b)
	err := writer.OutputLogFormatVersion()
	assert.Nil(t, err)
	var startTimeWritten int64 = 1000
	err = writer.OutputStartTime(startTimeWritten)
	assert.Nil(t, err)
	err = writer.OutputLogFormatVersion()
	assert.Nil(t, err)
	err = writer.OutputLegend()
	assert.Nil(t, err)
	got, _ := b.ReadString('\n')
	want := "#[Histogram log format version 1.3]\n"
	assert.Equal(t, want, got)
	got, _ = b.ReadString('\n')
	// avoid failing tests due to GMT time differences ( so we want all to be equal up until the first + )
	want = "#[StartTime: 1 (seconds since epoch), 1970-01-01"
	assert.Contains(t, got, want)
}

func TestHistogramLogWriterReader(t *testing.T) {
	var b bytes.Buffer
	writer := NewHistogramLogWriter(&b)
	err := writer.OutputLogFormatVersion()
	assert.Equal(t, nil, err)
	var startTimeWritten int64 = 1000
	err = writer.OutputStartTime(startTimeWritten)
	assert.Nil(t, err)
	err = writer.OutputLogFormatVersion()
	assert.Nil(t, err)
	err = writer.OutputLegend()
	assert.Nil(t, err)
	histogram := New(1, 1000, 3)
	for i := 0; i < 10; i++ {
		err = histogram.RecordValue(int64(i))
		assert.Nil(t, err)
	}
	histogram.SetStartTimeMs(1000)
	histogram.SetEndTimeMs(2000)
	err = writer.OutputIntervalHistogram(histogram)
	assert.Equal(t, nil, err)
	r := bytes.NewReader(b.Bytes())
	reader := NewHistogramLogReader(r)
	outHistogram, err := reader.NextIntervalHistogram()
	assert.Equal(t, nil, err)
	assert.Equal(t, histogram.TotalCount(), outHistogram.TotalCount())
	assert.Equal(t, histogram.LowestTrackableValue(), outHistogram.LowestTrackableValue())
	assert.Equal(t, histogram.HighestTrackableValue(), outHistogram.HighestTrackableValue())
	assert.Equal(t, histogram.StartTimeMs(), outHistogram.StartTimeMs())
	assert.Equal(t, histogram.EndTimeMs(), outHistogram.EndTimeMs())
}

// Interval 0 of both logV2 fixtures is the same jHiccup snapshot. These
// golden values pin the decoded contents so a regression in the reader or
// the V2 decoder is caught, rather than only that a non-nil histogram was
// returned.
const (
	goldenIntv0TotalCount int64 = 741
	goldenIntv0StartMs    int64 = 1441812279601
	goldenIntv0EndMs      int64 = 1441812280608
	goldenIntv0Max        int64 = 2768895
	goldenIntv0P50        int64 = 344063
	goldenIntv0P99        int64 = 409599
)

func assertGoldenInterval0(t *testing.T, h *Histogram) {
	t.Helper()
	assert.Equal(t, goldenIntv0TotalCount, h.TotalCount())
	assert.Equal(t, goldenIntv0StartMs, h.StartTimeMs())
	assert.Equal(t, goldenIntv0EndMs, h.EndTimeMs())
	assert.Equal(t, goldenIntv0Max, h.Max())
	assert.Equal(t, goldenIntv0P50, h.ValueAtPercentile(50))
	assert.Equal(t, goldenIntv0P99, h.ValueAtPercentile(99))
}

// drainAllIntervals reads every interval histogram from the reader and
// returns them, failing the test on any decode error.
func drainAllIntervals(t *testing.T, reader *HistogramLogReader) []*Histogram {
	t.Helper()
	var out []*Histogram
	for {
		h, err := reader.NextIntervalHistogram()
		assert.Nil(t, err)
		if h == nil {
			break
		}
		out = append(out, h)
	}
	return out
}

// TestHistogramLogReader_finalLineNoTrailingNewline verifies that the final
// interval line is still decoded when the log does not end with a newline.
// bufio.Reader.ReadString returns the buffered final line together with
// io.EOF; the reader must process it rather than drop it.
func TestHistogramLogReader_finalLineNoTrailingNewline(t *testing.T) {
	var b bytes.Buffer
	writer := NewHistogramLogWriter(&b)
	for k := 0; k < 3; k++ {
		h := New(1, 1000, 3)
		assert.Nil(t, h.RecordValue(int64(10+k)))
		h.SetStartTimeMs(int64(1000 * (k + 1)))
		h.SetEndTimeMs(int64(1000 * (k + 2)))
		assert.Nil(t, writer.OutputIntervalHistogram(h))
	}

	raw := b.Bytes()
	withNewline := drainAllIntervals(t, NewHistogramLogReader(bytes.NewReader(raw)))
	assert.Equal(t, 3, len(withNewline))

	// Strip the single trailing newline and confirm all three intervals
	// are still returned (previously the last one was silently dropped).
	stripped := raw
	if n := len(stripped); n > 0 && stripped[n-1] == '\n' {
		stripped = stripped[:n-1]
	}
	withoutNewline := drainAllIntervals(t, NewHistogramLogReader(bytes.NewReader(stripped)))
	assert.Equal(t, 3, len(withoutNewline))
	assert.Equal(t, withNewline[2].TotalCount(), withoutNewline[2].TotalCount())
	assert.Equal(t, withNewline[2].Max(), withoutNewline[2].Max())
	assert.Equal(t, withNewline[2].StartTimeMs(), withoutNewline[2].StartTimeMs())
}

func TestHistogramLogReader_logV2(t *testing.T) {
	dat, err := os.ReadFile("./test/jHiccup-2.0.7S.logV2.hlog")
	assert.Equal(t, nil, err)
	r := bytes.NewReader(dat)
	reader := NewHistogramLogReader(r)

	first, err := reader.NextIntervalHistogram()
	assert.Nil(t, err)
	assert.NotNil(t, first)
	assertGoldenInterval0(t, first)

	// Drain the rest and assert the full interval count.
	count := 1
	for {
		h, err := reader.NextIntervalHistogram()
		assert.Nil(t, err)
		if h == nil {
			break
		}
		count++
	}
	assert.Equal(t, 62, count)
}

func TestHistogramLogReader_tagged_log(t *testing.T) {
	dat, err := os.ReadFile("./test/tagged-Log.logV2.hlog")
	assert.Equal(t, nil, err)
	r := bytes.NewReader(dat)
	reader := NewHistogramLogReader(r)

	first, err := reader.NextIntervalHistogram()
	assert.Nil(t, err)
	assert.NotNil(t, first)
	assertGoldenInterval0(t, first)

	count := 1
	for {
		h, err := reader.NextIntervalHistogram()
		assert.Nil(t, err)
		if h == nil {
			break
		}
		count++
	}
	assert.Equal(t, 42, count)
}

func TestHistogramLogReaderRange(t *testing.T) {
	const epoch = 1_700_000_000_000
	for _, base := range []int64{0, epoch} {
		var buf bytes.Buffer
		w := NewHistogramLogWriter(&buf)
		if base != 0 {
			w.SetBaseTime(base)
			assert.NoError(t, w.OutputBaseTime(base))
		}
		for i, tag := range []string{"skipped", ""} {
			h := New(1, 1000, 3)
			h.SetTag(tag)
			h.SetStartTimeMs(epoch + 1 + int64(i)*100)
			h.SetEndTimeMs(h.StartTimeMs() + 100)
			assert.NoError(t, h.RecordValue(int64(i+1)))
			assert.NoError(t, w.OutputIntervalHistogram(h))
		}

		// Without a StartTime header, offsets are relative to the first interval.
		for _, absolute := range []bool{true, false} {
			r := NewHistogramLogReader(bytes.NewReader(buf.Bytes()))
			start := 0.1
			if absolute {
				start = float64(epoch+101) / 1000
			}
			h, err := r.NextIntervalHistogramWithRange(start, start, absolute)
			if err != nil || h == nil {
				t.Errorf("base=%d absolute=%t: expected second interval, got %v, %v", base, absolute, h, err)
				continue
			}
			assert.Equal(t, int64(epoch+101), h.StartTimeMs())
			assert.Equal(t, int64(2), h.Max())
			assert.Empty(t, h.Tag())
		}
	}
}
