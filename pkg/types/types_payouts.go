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
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
)

// EXISTING_CODE

type Payouts struct {
	BlockNumber base.Blknum    `json:"blockNumber"`
	Hash        base.Hash      `json:"hash"`
	Rewards     []RewardItem   `json:"rewards,omitempty"`
	Timestamp   base.Timestamp `json:"timestamp"`
	Withdrawals []Withdrawal   `json:"withdrawals,omitempty"`
	Calcs       *PayoutsCalcs  `json:"calcs,omitempty"`
	// EXISTING_CODE
	// EXISTING_CODE
}

func (s Payouts) String() string {
	bytes, _ := json.Marshal(s)
	return string(bytes)
}

func (s *Payouts) Model(chain, format string, verbose bool, extraOpts map[string]any) Model {
	var order []string

	props := NewModelProps(chain, format, verbose, extraOpts)

	rawNames := []Labeler{}
	model := s.RawMap(props, &rawNames)
	for k, v := range s.CalcMap(props) {
		model[k] = v
	}

	// EXISTING_CODE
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

// RawMap returns a map containing only the raw/base fields for this Payouts.
func (s *Payouts) RawMap(p *ModelProps, needed *[]Labeler) map[string]any {
	model := map[string]any{
		// EXISTING_CODE
		// EXISTING_CODE
	}

	// EXISTING_CODE
	// EXISTING_CODE

	return labelAddresses(p, model, needed)
}

// CalcMap returns a map containing the calculated/derived fields for this type.
func (s *Payouts) CalcMap(p *ModelProps) map[string]any {
	_ = p // delint
	model := map[string]any{
		// EXISTING_CODE
		// EXISTING_CODE
	}

	// EXISTING_CODE
	// EXISTING_CODE

	return model
}

func (s *Payouts) Date() string {
	return base.FormattedDate(s.Timestamp)
}

func (s *Payouts) CacheLocations() (string, string, string) {
	paddedId := fmt.Sprintf("%09d", s.BlockNumber)
	parts := make([]string, 3)
	parts[0] = paddedId[:2]
	parts[1] = paddedId[2:4]
	parts[2] = paddedId[4:6]
	subFolder := strings.ToLower("Payout") + "s"
	directory := filepath.Join(subFolder, filepath.Join(parts...))
	return directory, paddedId, "bin"
}

func (s *Payouts) MarshalCache(writer io.Writer) (err error) {
	// BlockNumber
	if err = base.WriteValue(writer, s.BlockNumber); err != nil {
		return err
	}

	// Hash
	if err = base.WriteValue(writer, &s.Hash); err != nil {
		return err
	}

	// Rewards
	rewards := make([]base.Marshaler, 0, len(s.Rewards))
	for _, reward := range s.Rewards {
		rewards = append(rewards, &reward)
	}
	if err = base.WriteValue(writer, rewards); err != nil {
		return err
	}

	// Timestamp
	if err = base.WriteValue(writer, s.Timestamp); err != nil {
		return err
	}

	// Withdrawals
	withdrawals := make([]base.Marshaler, 0, len(s.Withdrawals))
	for _, withdrawal := range s.Withdrawals {
		withdrawals = append(withdrawals, &withdrawal)
	}
	if err = base.WriteValue(writer, withdrawals); err != nil {
		return err
	}

	return nil
}

func (s *Payouts) UnmarshalCache(fileVersion uint64, reader io.Reader) (err error) {
	// Check for compatibility and return cache.ErrIncompatibleVersion to invalidate this item (see #3638)
	// EXISTING_CODE
	// EXISTING_CODE

	// BlockNumber
	if err = base.ReadValue(reader, &s.BlockNumber, fileVersion); err != nil {
		return err
	}

	// Hash
	if err = base.ReadValue(reader, &s.Hash, fileVersion); err != nil {
		return err
	}

	// Rewards
	s.Rewards = make([]RewardItem, 0)
	if err = base.ReadValue(reader, &s.Rewards, fileVersion); err != nil {
		return err
	}

	// Timestamp
	if err = base.ReadValue(reader, &s.Timestamp, fileVersion); err != nil {
		return err
	}

	// Withdrawals
	s.Withdrawals = make([]Withdrawal, 0)
	if err = base.ReadValue(reader, &s.Withdrawals, fileVersion); err != nil {
		return err
	}

	return s.FinishUnmarshal(fileVersion)
}

// FinishUnmarshal is used by the cache. It may be unused depending on auto-code-gen
func (s *Payouts) FinishUnmarshal(fileVersion uint64) error {
	_ = fileVersion
	s.Calcs = nil
	// EXISTING_CODE
	// Withdrawals do not keep their block's number and timestamp in the cache; they come from here.
	for i := range s.Withdrawals {
		s.Withdrawals[i].BlockNumber = s.BlockNumber
		s.Withdrawals[i].Timestamp = s.Timestamp
	}
	// EXISTING_CODE
	return nil
}

// PayoutsCalcs holds lazy-loaded calculated fields for Payouts
type PayoutsCalcs struct {
	// EXISTING_CODE
	// EXISTING_CODE
}

func (s *Payouts) EnsureCalcs(p *ModelProps, fieldFilter []string) error {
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

	s.Calcs = &PayoutsCalcs{}
	return json.Unmarshal(jsonBytes, s.Calcs)
}

// EXISTING_CODE
// EXISTING_CODE
