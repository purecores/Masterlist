package bomdiff

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"fmt"
	"sync"
)

//go:embed sample_rs.json.gz
var rsSampleGZ []byte

// SampleBundle holds the built-in RS-I C4 reference dataset (two SAP BOMs + VC checklist)
// ported directly from purecores/elec-bom-diff/shared/sampleData.json.
type SampleBundle struct {
	BomA   RawBomDataset   `json:"bomA"`
	BomB   RawBomDataset   `json:"bomB"`
	VcList VcChecklistData `json:"vcList"`
}

var (
	rsSampleOnce sync.Once
	rsSampleData *SampleBundle
	rsSampleErr  error
)

// LoadRSSampleBundle returns a fresh copy of the built-in RS-I C4 sample BOMs and VC checklist.
func LoadRSSampleBundle() (*SampleBundle, error) {
	rsSampleOnce.Do(func() {
		gr, err := gzip.NewReader(bytes.NewReader(rsSampleGZ))
		if err != nil {
			rsSampleErr = fmt.Errorf("open embedded RS sample gzip: %w", err)
			return
		}
		defer gr.Close()
		var bundle SampleBundle
		if err := json.NewDecoder(gr).Decode(&bundle); err != nil {
			rsSampleErr = fmt.Errorf("decode embedded RS sample json: %w", err)
			return
		}
		for i := range bundle.VcList.Substitutes {
			if bundle.VcList.Substitutes[i].Source == "" {
				bundle.VcList.Substitutes[i].Source = "vc"
			}
		}
		rsSampleData = &bundle
	})
	if rsSampleErr != nil {
		return nil, rsSampleErr
	}

	// Return a shallow-safe copy of slices so callers can mutate options/rules independently.
	out := &SampleBundle{
		BomA: RawBomDataset{
			Meta: rsSampleData.BomA.Meta,
			Rows: append([]RawBomRow(nil), rsSampleData.BomA.Rows...),
		},
		BomB: RawBomDataset{
			Meta: rsSampleData.BomB.Meta,
			Rows: append([]RawBomRow(nil), rsSampleData.BomB.Rows...),
		},
		VcList: VcChecklistData{
			FileName:    rsSampleData.VcList.FileName,
			SheetName:   rsSampleData.VcList.SheetName,
			Items:       append([]VcItem(nil), rsSampleData.VcList.Items...),
			Substitutes: append([]SubstituteRule(nil), rsSampleData.VcList.Substitutes...),
		},
	}
	return out, nil
}
