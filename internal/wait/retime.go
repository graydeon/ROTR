package wait

import (
	"archive/zip"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"strings"
)

// Retime copies the feed zip at src to dst with every stop time of the trips in only moved by
// off[route] seconds. Trips of other service days keep their times: their vehicle blocks were not
// checked. Every other file is copied byte for byte. It returns the stop times moved. dst is written
// under another name first, so a failure leaves nothing there and src may be dst.
func Retime(src, dst string, off map[string]int32, only map[string]bool) (int, error) {
	tmp := dst + ".part"
	moved, err := retime(src, tmp, off, only)
	if err == nil {
		err = os.Rename(tmp, dst)
	}
	if err != nil {
		os.Remove(tmp)
		return 0, err
	}
	return moved, nil
}

func retime(src, dst string, off map[string]int32, only map[string]bool) (int, error) {
	route := map[string]string{}
	if err := readCSV(src, "trips.txt", []string{"trip_id", "route_id"}, func(r []string) {
		if only[r[0]] {
			route[r[0]] = r[1]
		}
	}); err != nil {
		return 0, err
	}
	z, err := zip.OpenReader(src)
	if err != nil {
		return 0, err
	}
	defer z.Close()
	f, err := os.Create(dst)
	if err != nil {
		return 0, err
	}
	defer f.Close() // on an error; the last line closes it otherwise
	zw := zip.NewWriter(f)
	moved := 0
	for _, zf := range z.File {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: zf.Name, Method: zip.Deflate, Modified: zf.Modified})
		if err != nil {
			return 0, err
		}
		r, err := zf.Open()
		if err != nil {
			return 0, err
		}
		if zf.Name == "stop_times.txt" {
			moved, err = retimeStopTimes(r, w, route, off)
		} else {
			_, err = io.Copy(w, r)
		}
		r.Close()
		if err != nil {
			return 0, fmt.Errorf("%s: %w", zf.Name, err)
		}
	}
	if err := zw.Close(); err != nil {
		return 0, err
	}
	return moved, f.Close()
}

func retimeStopTimes(r io.Reader, w io.Writer, route map[string]string, off map[string]int32) (int, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	cw := csv.NewWriter(w)
	head, err := cr.Read()
	if err != nil {
		return 0, err
	}
	col := map[string]int{}
	for i, h := range head {
		col[strings.TrimPrefix(h, "\ufeff")] = i
	}
	if err := cw.Write(head); err != nil {
		return 0, err
	}
	moved := 0
	for {
		row, err := cr.Read()
		if err == io.EOF {
			break
		} else if err != nil {
			return 0, err
		}
		if o := off[route[row[col["trip_id"]]]]; o != 0 {
			for _, c := range []string{"arrival_time", "departure_time"} {
				i, ok := col[c]
				if !ok || i >= len(row) || row[i] == "" {
					continue
				}
				t := hms(row[i])
				if t == None || t+o < 0 {
					return 0, fmt.Errorf("trip %s: cannot move %q by %d s", row[col["trip_id"]], row[i], o)
				}
				t += o
				row[i] = fmt.Sprintf("%02d:%02d:%02d", t/3600, t/60%60, t%60)
			}
			moved++
		}
		if err := cw.Write(row); err != nil {
			return 0, err
		}
	}
	cw.Flush()
	return moved, cw.Error()
}
