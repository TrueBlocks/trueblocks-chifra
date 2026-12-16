// Copyright 2016, 2024 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.
/*
 * Parts of this file were auto generated. Edit only those parts of
 * the code inside of 'EXISTING_CODE' tags.
 */

package types

// EXISTING_CODE
import (
	"encoding/json"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
)

// EXISTING_CODE

type Neighbor struct {
	Address          base.Address   `json:"address"`
	AddressName      string         `json:"addressName,omitempty"`
	BlockNumber      uint32         `json:"blockNumber"`
	NeighborOf       base.Address   `json:"neighborOf,omitempty"`
	NeighborOfName   string         `json:"neighborOfName,omitempty"`
	Reason           string         `json:"reason,omitempty"`
	Timestamp        base.Timestamp `json:"timestamp"`
	TraceIndex       uint32         `json:"traceIndex,omitempty"`
	TransactionIndex uint32         `json:"transactionIndex"`
	Calcs            *NeighborCalcs `json:"calcs,omitempty"`
	// EXISTING_CODE
	// EXISTING_CODE
}

func (s Neighbor) String() string {
	bytes, _ := json.Marshal(s)
	return string(bytes)
}

func (s *Neighbor) Model(chain, format string, verbose bool, extraOpts map[string]any) Model {
	var order []string

	props := NewModelProps(chain, format, verbose, extraOpts)

	rawNames := []Labeler{
		NewLabeler(s.Address, "address"),
		NewLabeler(s.NeighborOf, "neighborOf"),
	}
	model := s.RawMap(props, &rawNames)
	for k, v := range s.CalcMap(props) {
		model[k] = v
	}

	// EXISTING_CODE
	order = []string{
		"address",
		"blockNumber",
		"transactionIndex",
		"traceIndex",
		"reason",
	}
	if extraOpts["neighborOf"] == true {
		// several export addresses: say whose neighbor each row is
		order = append([]string{"neighborOf"}, order...)
	}
	if verbose {
		order = append(order, "timestamp", "date")
	}
	// EXISTING_CODE

	for _, item := range rawNames {
		key := item.name + "Name"
		if _, exists := model[key]; exists {
			order = append(order, key)
		}
	}
	order = reorderFields(order)

	return Model{
		Data:  model,
		Order: order,
	}
}

// RawMap returns a map containing only the raw/base fields for this Neighbor.
func (s *Neighbor) RawMap(p *ModelProps, needed *[]Labeler) map[string]any {
	model := map[string]any{
		// EXISTING_CODE
		"address":          s.Address,
		"blockNumber":      s.BlockNumber,
		"transactionIndex": s.TransactionIndex,
		// EXISTING_CODE
	}

	// EXISTING_CODE
	if s.TraceIndex > 0 {
		model["traceIndex"] = s.TraceIndex
	} else if p.Format != "json" {
		model["traceIndex"] = ""
	}
	if s.Reason != "" || p.Format != "json" {
		model["reason"] = s.Reason
	}
	if p.Verbose {
		model["timestamp"] = s.Timestamp
	}
	if p.ExtraOpts["neighborOf"] == true {
		model["neighborOf"] = s.NeighborOf
	} else {
		dropLabeler(needed, "neighborOf")
	}
	// EXISTING_CODE

	return labelAddresses(p, model, needed)
}

// CalcMap returns a map containing the calculated/derived fields for this type.
func (s *Neighbor) CalcMap(p *ModelProps) map[string]any {
	_ = p // delint
	model := map[string]any{
		// EXISTING_CODE
		// EXISTING_CODE
	}

	// EXISTING_CODE
	if p.Verbose {
		model["date"] = s.Date()
	}
	// EXISTING_CODE

	return model
}

func (s *Neighbor) Date() string {
	return base.FormattedDate(s.Timestamp)
}

// FinishUnmarshal is used by the cache. It may be unused depending on auto-code-gen
func (s *Neighbor) FinishUnmarshal(fileVersion uint64) error {
	_ = fileVersion
	s.Calcs = nil
	// EXISTING_CODE
	// EXISTING_CODE
	return nil
}

// NeighborCalcs holds lazy-loaded calculated fields for Neighbor
type NeighborCalcs struct {
	// EXISTING_CODE
	Date string `json:"date,omitempty"`
	// EXISTING_CODE
}

func (s *Neighbor) EnsureCalcs(p *ModelProps, fieldFilter []string) error {
	_ = fieldFilter // delint
	if s.Calcs != nil {
		return nil
	}

	calcMap := s.CalcMap(p)
	if len(calcMap) == 0 {
		return nil
	}

	jsonBytes, err := json.Marshal(calcMap)
	if err != nil {
		return err
	}

	s.Calcs = &NeighborCalcs{}
	return json.Unmarshal(jsonBytes, s.Calcs)
}

// EXISTING_CODE
// EXISTING_CODE
