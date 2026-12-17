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

type Abi struct {
	Address        base.Address `json:"address"`
	AddressName    string       `json:"addressName,omitempty"`
	FileSize       int64        `json:"fileSize"`
	Functions      []Function   `json:"functions"`
	HasConstructor bool         `json:"hasConstructor"`
	HasFallback    bool         `json:"hasFallback"`
	IsEmpty        bool         `json:"isEmpty"`
	IsKnown        bool         `json:"isKnown"`
	LastModDate    string       `json:"lastModDate"`
	NEvents        int64        `json:"nEvents"`
	NFunctions     int64        `json:"nFunctions"`
	Name           string       `json:"name"`
	Path           string       `json:"path"`
	Calcs          *AbiCalcs    `json:"calcs,omitempty"`
	// EXISTING_CODE
	// EXISTING_CODE
}

func (s Abi) String() string {
	bytes, _ := json.Marshal(s)
	return string(bytes)
}

func (s *Abi) Model(chain, format string, verbose bool, extraOpts map[string]any) Model {
	var order []string

	props := NewModelProps(chain, format, verbose, extraOpts)

	rawNames := []Labeler{
		NewLabeler(s.Address, "address"),
	}
	model := s.RawMap(props, &rawNames)
	for k, v := range s.CalcMap(props) {
		model[k] = v
	}

	// EXISTING_CODE
	if extraOpts["list"] == true {
		order = []string{
			"address",
			"name",
			"lastModDate",
			"fileSize",
			"isKnown",
		}

		if verbose {
			if format != "json" {
				order = append(order, "isEmpty")
			}
			order = append(order, "nFunctions", "nEvents")
			if format != "json" {
				order = append(order, "hasConstructor", "hasFallback")
			}
			order = append(order, "path")
		}
	} else {
		order = append(order, s.Address.Hex())
		for _, item := range rawNames {
			key := item.name + "Name"
			if _, exists := model[key]; exists {
				order = append(order, key)
			}
		}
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

// RawMap returns a map containing only the raw/base fields for this Abi.
func (s *Abi) RawMap(p *ModelProps, needed *[]Labeler) map[string]any {
	model := map[string]any{
		// EXISTING_CODE
		// EXISTING_CODE
	}

	// EXISTING_CODE
	if p.ExtraOpts["list"] == true {
		model = map[string]any{
			"address":     s.Address,
			"name":        s.Name,
			"lastModDate": s.LastModDate,
			"fileSize":    s.FileSize,
			"isKnown":     s.IsKnown,
		}

		if s.IsKnown {
			model["address"] = ""
		}
		if p.Format == "json" && s.Address.IsZero() {
			delete(model, "address")
		}

		if p.Verbose {
			if p.Format == "json" {
				if s.IsEmpty {
					model["isEmpty"] = s.IsEmpty
				}
			} else {
				model["isEmpty"] = s.IsEmpty
			}
			model["nFunctions"] = s.NFunctions
			model["nEvents"] = s.NEvents
			if p.Format == "json" {
				if s.HasConstructor {
					model["hasConstructor"] = s.HasConstructor
				}
				if s.HasFallback {
					model["hasFallback"] = s.HasFallback
				}
			} else {
				model["hasConstructor"] = s.HasConstructor
				model["hasFallback"] = s.HasFallback
			}
			model["path"] = s.Path
		}

		// Handle address labeling for list mode (but not if IsKnown)
		if !s.IsKnown {
			return labelAddresses(p, model, needed)
		}
	} else {
		model[s.Address.Hex()] = s.Functions
	}
	// EXISTING_CODE

	return labelAddresses(p, model, needed)
}

// CalcMap returns a map containing the calculated/derived fields for this type.
func (s *Abi) CalcMap(p *ModelProps) map[string]any {
	_ = p // delint
	model := map[string]any{
		// EXISTING_CODE
		// EXISTING_CODE
	}

	// EXISTING_CODE
	if p.ExtraOpts["list"] == true && !s.IsKnown {
		// This handles the special case where we override the name field
		if name, loaded, found := labelAddress(p.ExtraOpts, s.Address); found {
			model["name"] = name.Name
		} else if loaded {
			model["name"] = ""
		}
		return model
	}
	// EXISTING_CODE

	return model
}

// AbiCalcs holds lazy-loaded calculated fields for Abi
type AbiCalcs struct {
	// EXISTING_CODE
	// EXISTING_CODE
}

func (s *Abi) EnsureCalcs(p *ModelProps, fieldFilter []string) error {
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

	s.Calcs = &AbiCalcs{}
	return json.Unmarshal(jsonBytes, s.Calcs)
}

// EXISTING_CODE
// EXISTING_CODE
