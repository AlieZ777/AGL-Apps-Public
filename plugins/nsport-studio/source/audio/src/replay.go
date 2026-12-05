package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
)

// Replay uses the original observations, not their previous render flags.
func replay(input, dir, out string, gain float64) error {
	if input == out {
		return errors.New("input and output must differ")
	}
	f, err := os.Open(input)
	if err != nil {
		return err
	}
	defer f.Close()
	var obs []observation
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var o observation
		if err := json.Unmarshal(sc.Bytes(), &o); err != nil {
			return err
		}
		if o.ElapsedMS < 0 || o.ElapsedMS > 90000 || len(obs) >= 1000 || (len(obs) > 0 && o.ElapsedMS <= obs[len(obs)-1].ElapsedMS) {
			return errors.New("invalid timing")
		}
		if math.IsNaN(o.Value) || math.IsInf(o.Value, 0) || math.Abs(o.Value) > 100 {
			o.Valid = false
		}
		obs = append(obs, o)
	}
	if err := sc.Err(); err != nil {
		return err
	}
	if len(obs) == 0 {
		return errors.New("empty replay")
	}
	e, err := load(dir, gain)
	if err != nil {
		return err
	}
	end := ((obs[len(obs)-1].ElapsedMS + 499) / 500) * 500
	if end > 90000 {
		end = 90000
	}
	if end == 0 {
		end = 500
	}
	data := make([]byte, 0, int(end)*rate*4/1000)
	j := -1
	for t := int64(0); t < end; t += 100 {
		for j+1 < len(obs) && obs[j+1].ElapsedMS <= t {
			j++
		}
		if j < 0 || t-obs[j].ElapsedMS > 1000 {
			data = append(data, e.block(0, false)...)
			continue
		}
		v, ok, _ := mapLoad(obs[j].Sample)
		data = append(data, e.block(v, ok)...)
	}
	o, err := os.OpenFile(out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	o.Close()
	if err := writeWav(out, data); err != nil {
		return err
	}
	fmt.Println("Offline replay saved:", out)
	return nil
}
