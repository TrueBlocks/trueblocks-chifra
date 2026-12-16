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

type NeighborCount struct {
	Address        base.Address        `json:"address"`
	AddressName    string              `json:"addressName,omitempty"`
	Count          uint64              `json:"count"`
	NeighborOf     base.Address        `json:"neighborOf,omitempty"`
	NeighborOfName string              `json:"neighborOfName,omitempty"`
	Role           string              `json:"role"`
	Calcs          *NeighborCountCalcs `json:"calcs,omitempty"`
	// EXISTING_CODE
	// EXISTING_CODE
}

func (s NeighborCount) String() string {
	bytes, _ := json.Marshal(s)
	return string(bytes)
}

func (s *NeighborCount) Model(chain, format string, verbose bool, extraOpts map[string]any) Model {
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
	if extraOpts["neighborOf"] == true {
		// several export addresses: say whose neighbors are counted
		order = append(order, "neighborOf")
	}
	// roles are known only with --verbose
	if verbose {
		order = append(order, "role")
	}
	order = append(order, "address", "count")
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

// RawMap returns a map containing only the raw/base fields for this NeighborCount.
func (s *NeighborCount) RawMap(p *ModelProps, needed *[]Labeler) map[string]any {
	model := map[string]any{
		// EXISTING_CODE
		"address": s.Address,
		"count":   s.Count,
		// EXISTING_CODE
	}

	// EXISTING_CODE
	if p.Verbose {
		model["role"] = s.Role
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
func (s *NeighborCount) CalcMap(p *ModelProps) map[string]any {
	_ = p // delint
	model := map[string]any{
		// EXISTING_CODE
		// EXISTING_CODE
	}

	// EXISTING_CODE
	// EXISTING_CODE

	return model
}

// FinishUnmarshal is used by the cache. It may be unused depending on auto-code-gen
func (s *NeighborCount) FinishUnmarshal(fileVersion uint64) error {
	_ = fileVersion
	s.Calcs = nil
	// EXISTING_CODE
	// EXISTING_CODE
	return nil
}

// NeighborCountCalcs holds lazy-loaded calculated fields for NeighborCount
type NeighborCountCalcs struct {
	// EXISTING_CODE
	// EXISTING_CODE
}

func (s *NeighborCount) EnsureCalcs(p *ModelProps, fieldFilter []string) error {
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

	s.Calcs = &NeighborCountCalcs{}
	return json.Unmarshal(jsonBytes, s.Calcs)
}

// EXISTING_CODE
// EXISTING_CODE
