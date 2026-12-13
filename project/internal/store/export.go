package store

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"io"
	"strconv"
	"time"

	"lookout/internal/analytics"
)

func WriteCSV(ctx context.Context, w io.Writer, q Queryer, f Filter) error {
	if _, err := io.WriteString(w, "\xEF\xBB\xBF"); err != nil {
		return err
	}
	cw := csv.NewWriter(w)
	cw.Write([]string{"id", "type", "time", "source_id", "track_id", "class", "rule_id", "direction", "frame_seq", "confidence", "snapshot_path"})
	err := q.Query(ctx, f, func(e analytics.Event) error {
		return cw.Write([]string{strconv.FormatInt(e.ID, 10), string(e.Type), e.Time.Format(time.RFC3339Nano), e.SourceID,
			strconv.FormatInt(e.TrackID, 10), e.Class, e.RuleID, e.Direction, strconv.FormatInt(e.FrameSeq, 10),
			strconv.FormatFloat(e.Confidence, 'f', 3, 64), e.SnapshotPath})
	})
	cw.Flush()
	if err == nil {
		err = cw.Error()
	}
	return err
}

func WriteJSON(ctx context.Context, w io.Writer, q Queryer, f Filter) error {
	if _, err := io.WriteString(w, "["); err != nil {
		return err
	}
	first := true
	enc := json.NewEncoder(w)
	err := q.Query(ctx, f, func(e analytics.Event) error {
		if !first {
			if _, err := io.WriteString(w, ","); err != nil {
				return err
			}
		}
		first = false
		return enc.Encode(e)
	})
	if err != nil {
		return err
	}
	_, err = io.WriteString(w, "]")
	return err
}
