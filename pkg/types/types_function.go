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
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/TrueBlocks/trueblocks-chifra/v6/pkg/base"
	"github.com/ethereum/go-ethereum/accounts/abi"
)

// `payable` was present in ABIs before Solidity 0.5.0 and was replaced by `stateMutability`
// https://docs.soliditylang.org/en/develop/050-breaking-changes.html#command-line-and-json-interfaces
// EXISTING_CODE

type Function struct {
	Anonymous       bool           `json:"anonymous,omitempty"`
	Constant        bool           `json:"constant,omitempty"`
	Encoding        string         `json:"encoding"`
	Inputs          []Parameter    `json:"inputs"`
	Message         string         `json:"message,omitempty"`
	Name            string         `json:"name"`
	Outputs         []Parameter    `json:"outputs"`
	Signature       string         `json:"signature,omitempty"`
	StateMutability string         `json:"stateMutability,omitempty"`
	FunctionType    string         `json:"type"`
	Calcs           *FunctionCalcs `json:"calcs,omitempty"`
	// EXISTING_CODE
	payable   bool
	abiMethod *abi.Method
	abiEvent  *abi.Event
	source    string // where the definition came from, when not the default (known) path
	known     bool   // the definition came from the known set
	// bytes left at the end of the input (or event data) and the output by a definition that
	// fits only loosely; shown, never decoded
	extraBytes       []byte
	extraOutputBytes []byte
	// EXISTING_CODE
}

func (s Function) String() string {
	bytes, _ := json.Marshal(s)
	return string(bytes)
}

func (s *Function) Model(chain, format string, verbose bool, extraOpts map[string]any) Model {
	var order []string

	props := NewModelProps(chain, format, verbose, extraOpts)

	rawNames := []Labeler{}
	model := s.RawMap(props, &rawNames)
	for k, v := range s.CalcMap(props) {
		model[k] = v
	}

	// EXISTING_CODE
	if extraOpts["encodingSignatureOnly"] == true {
		return Model{
			Data: map[string]any{
				"encoding":  s.Encoding,
				"signature": s.Signature,
			},
			Order: []string{"encoding", "signature"},
		}
	}

	order = []string{
		"encoding",
		"type",
		"name",
		"signature",
	}

	if format == "json" && verbose {
		if s.Inputs != nil {
			order = append(order, "inputs")
		}
		if s.Outputs != nil {
			order = append(order, "outputs")
		}
	}
	if format == "json" && s.FunctionType == "function" {
		order = append(order, "stateMutability")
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

// RawMap returns a map containing only the raw/base fields for this Function.
func (s *Function) RawMap(p *ModelProps, needed *[]Labeler) map[string]any {
	model := map[string]any{
		// EXISTING_CODE
		"encoding":  s.Encoding,
		"name":      s.Name,
		"signature": s.Signature,
		"type":      s.FunctionType,
		// EXISTING_CODE
	}

	// EXISTING_CODE
	if p.Format == "json" && s.FunctionType == "function" {
		model["stateMutability"] = s.StateMutability
	}
	// EXISTING_CODE

	return labelAddresses(p, model, needed)
}

// CalcMap returns a map containing the calculated/derived fields for this type.
func (s *Function) CalcMap(p *ModelProps) map[string]any {
	_ = p // delint
	model := map[string]any{
		// EXISTING_CODE
		// EXISTING_CODE
	}

	// EXISTING_CODE
	if p.Format == "json" {
		getParameterModels := func(params []Parameter) []map[string]any {
			result := make([]map[string]any, len(params))
			for index, param := range params {
				result[index] = param.Model(p.Chain, p.Format, p.Verbose, p.ExtraOpts).Data
				result[index]["name"] = param.DisplayName(index)
			}
			return result
		}
		if p.Verbose {
			inputs := getParameterModels(s.Inputs)
			if inputs != nil {
				model["inputs"] = inputs
			}
			outputs := getParameterModels(s.Outputs)
			if outputs != nil {
				model["outputs"] = outputs
			}
		}
	}
	// EXISTING_CODE

	return model
}

func (s *Function) MarshalCache(writer io.Writer) (err error) {
	// Anonymous
	if err = base.WriteValue(writer, s.Anonymous); err != nil {
		return err
	}

	// Constant
	if err = base.WriteValue(writer, s.Constant); err != nil {
		return err
	}

	// Encoding
	if err = base.WriteValue(writer, s.Encoding); err != nil {
		return err
	}

	// Inputs
	inputs := make([]base.Marshaler, 0, len(s.Inputs))
	for _, input := range s.Inputs {
		inputs = append(inputs, &input)
	}
	if err = base.WriteValue(writer, inputs); err != nil {
		return err
	}

	// Message
	if err = base.WriteValue(writer, s.Message); err != nil {
		return err
	}

	// Name
	if err = base.WriteValue(writer, s.Name); err != nil {
		return err
	}

	// Outputs
	outputs := make([]base.Marshaler, 0, len(s.Outputs))
	for _, output := range s.Outputs {
		outputs = append(outputs, &output)
	}
	if err = base.WriteValue(writer, outputs); err != nil {
		return err
	}

	// Signature
	if err = base.WriteValue(writer, s.Signature); err != nil {
		return err
	}

	// StateMutability
	if err = base.WriteValue(writer, s.StateMutability); err != nil {
		return err
	}

	// FunctionType
	if err = base.WriteValue(writer, s.FunctionType); err != nil {
		return err
	}

	return nil
}

func (s *Function) UnmarshalCache(fileVersion uint64, reader io.Reader) (err error) {
	// Check for compatibility and return cache.ErrIncompatibleVersion to invalidate this item (see #3638)
	// EXISTING_CODE
	// EXISTING_CODE

	// Anonymous
	if err = base.ReadValue(reader, &s.Anonymous, fileVersion); err != nil {
		return err
	}

	// Constant
	if err = base.ReadValue(reader, &s.Constant, fileVersion); err != nil {
		return err
	}

	// Encoding
	if err = base.ReadValue(reader, &s.Encoding, fileVersion); err != nil {
		return err
	}

	// Inputs
	s.Inputs = make([]Parameter, 0)
	if err = base.ReadValue(reader, &s.Inputs, fileVersion); err != nil {
		return err
	}

	// Message
	if err = base.ReadValue(reader, &s.Message, fileVersion); err != nil {
		return err
	}

	// Name
	if err = base.ReadValue(reader, &s.Name, fileVersion); err != nil {
		return err
	}

	// Outputs
	s.Outputs = make([]Parameter, 0)
	if err = base.ReadValue(reader, &s.Outputs, fileVersion); err != nil {
		return err
	}

	// Signature
	if err = base.ReadValue(reader, &s.Signature, fileVersion); err != nil {
		return err
	}

	// StateMutability
	if err = base.ReadValue(reader, &s.StateMutability, fileVersion); err != nil {
		return err
	}

	// FunctionType
	if err = base.ReadValue(reader, &s.FunctionType, fileVersion); err != nil {
		return err
	}

	return s.FinishUnmarshal(fileVersion)
}

// FinishUnmarshal is used by the cache. It may be unused depending on auto-code-gen
func (s *Function) FinishUnmarshal(fileVersion uint64) error {
	_ = fileVersion
	s.Calcs = nil
	// EXISTING_CODE
	// EXISTING_CODE
	return nil
}

// FunctionCalcs holds lazy-loaded calculated fields for Function
type FunctionCalcs struct {
	// EXISTING_CODE
	Inputs  []interface{} `json:"inputs,omitempty"`
	Outputs []interface{} `json:"outputs,omitempty"`
	// EXISTING_CODE
}

func (s *Function) EnsureCalcs(p *ModelProps, fieldFilter []string) error {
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

	s.Calcs = &FunctionCalcs{}
	return json.Unmarshal(jsonBytes, s.Calcs)
}

// EXISTING_CODE
//

func (s *Function) Clone() *Function {
	shallowCopy := *s
	shallowCopy.Inputs = make([]Parameter, len(s.Inputs))
	shallowCopy.Outputs = make([]Parameter, len(s.Outputs))
	copy(shallowCopy.Inputs, s.Inputs)
	copy(shallowCopy.Outputs, s.Outputs)
	return &shallowCopy
}

func FunctionFromAbiEvent(ethEvent *abi.Event) *Function {
	// ID is encoded signature
	encSig := strings.ToLower(ethEvent.ID.Hex())
	inputs := argumentsToParameters(ethEvent.Inputs)
	function := &Function{
		Encoding:     encSig,
		Signature:    ethEvent.Sig,
		Name:         ethEvent.RawName,
		FunctionType: "event",
		Anonymous:    ethEvent.Anonymous,
		Inputs:       inputs,
	}
	function.SetAbiEvent(ethEvent)
	return function
}

// FunctionFromAbiMethod converts go-ethereum's abi.Method to our Function
func FunctionFromAbiMethod(ethMethod *abi.Method) *Function {
	// method.ID is our "four-byte"
	fourByte := "0x" + base.Bytes2Hex(ethMethod.ID)

	var functionType string
	switch ethMethod.Type {
	case abi.Constructor:
		functionType = "constructor"
	case abi.Fallback:
		functionType = "fallback"
	case abi.Receive:
		functionType = "receive"
	default:
		functionType = "function"
	}

	inputs := argumentsToParameters(ethMethod.Inputs)
	outputs := argumentsToParameters(ethMethod.Outputs)
	stateMutability := ethMethod.StateMutability
	if stateMutability == "" {
		// Legacy ABI formats
		if ethMethod.Constant {
			stateMutability = "view"
		} else {
			stateMutability = "nonpayable"
		}
	}
	if ethMethod.Payable {
		stateMutability = "payable"
	}
	function := &Function{
		Encoding:        fourByte,
		Signature:       ethMethod.Sig,
		Name:            ethMethod.RawName,
		FunctionType:    functionType,
		Constant:        ethMethod.Constant,
		StateMutability: stateMutability,
		Inputs:          inputs,
		Outputs:         outputs,
	}
	function.SetAbiMethod(ethMethod)
	return function
}

// argumentsToParameters converts slice of go-ethereum's Argument to slice of
// Parameter
func argumentsToParameters(args []abi.Argument) (result []Parameter) {
	result = make([]Parameter, len(args))
	for index, arg := range args {
		result[index] = typeToParameter(&arg.Type)
		result[index].Name = arg.Name
		result[index].Indexed = arg.Indexed
	}
	return
}

func getInternalType(abiType *abi.Type) (result string) {
	result = abiType.TupleRawName
	if result == "" {
		result = abiType.String()
	}
	return
}

// typeToParameter describes a type the way an ABI file does: a structure is "tuple" ("tuple[]" for
// a list of them, "tuple[3]" for a fixed number) and lists its fields, each with its name, at every
// level. go-ethereum keeps a list's fields on the list's element type, so lists are followed down.
func typeToParameter(abiType *abi.Type) Parameter {
	typeName, components := abiTypeName(abiType)
	internalType := getInternalType(abiType)
	if components != nil {
		// Solidity's own name for a structure (struct Foo.Bar[]) is not kept by go-ethereum, and
		// the fields say everything; print none rather than a made-up one
		internalType = ""
	}
	return Parameter{
		ParameterType: typeName,
		InternalType:  internalType,
		Components:    components,
	}
}

func abiTypeName(abiType *abi.Type) (string, []Parameter) {
	switch abiType.T {
	case abi.TupleTy:
		components := make([]Parameter, len(abiType.TupleElems))
		for i, elem := range abiType.TupleElems {
			components[i] = typeToParameter(elem)
			components[i].Name = abiType.TupleRawNames[i]
		}
		return "tuple", components
	case abi.SliceTy:
		inner, components := abiTypeName(abiType.Elem)
		return inner + "[]", components
	case abi.ArrayTy:
		inner, components := abiTypeName(abiType.Elem)
		return inner + "[" + strconv.Itoa(abiType.Size) + "]", components
	}
	return abiType.String(), nil
}

func (s *Function) AbiMethodFromFunction() (ethMethod *abi.Method, err error) {
	if !s.IsMethod() {
		err = fmt.Errorf("FunctionToAbiMethod called for an event")
		return
	}

	removeUnknownTuples(s)
	jsonAbi, err := json.Marshal([]any{s})
	if err != nil {
		return
	}
	res, err := abi.JSON(bytes.NewReader(jsonAbi))
	if err != nil {
		return
	}
	found, ok := res.Methods[s.Name]
	if !ok {
		err = fmt.Errorf("generating ABI method: method not found: %s", s.Name)
		return
	}
	ethMethod = &found
	return
}

func (s *Function) AbiEventFromFunction() (ethMethod *abi.Event, err error) {
	if s.IsMethod() {
		err = fmt.Errorf("functionToAbiEvent called for a method")
		return
	}

	removeUnknownTuples(s)
	jsonAbi, err := json.Marshal([]any{s})
	if err != nil {
		return
	}
	res, err := abi.JSON(bytes.NewReader(jsonAbi))
	if err != nil {
		return
	}
	found, ok := res.Events[s.Name]
	if !ok {
		err = fmt.Errorf("generating ABI method: method not found: %s", s.Name)
		return
	}
	ethMethod = &found
	return
}

// removeUnknownTuples replaces unknown tuple type with `bytes` type.
// A tuple is unknown if we don't know its components (this can happen for
// inputs/outputs of internal methods)
func removeUnknownTuples(function *Function) {
	remove := func(params []Parameter) {
		for i := 0; i < len(params); i++ {
			param := params[i]
			parameterType := param.ParameterType
			// Unknown struct
			if (parameterType == "()" || parameterType == "()[]") ||
				(strings.HasPrefix(parameterType, "tuple") && len(param.Components) == 0) {
				params[i].ParameterType = "bytes"
			}
		}
	}

	remove(function.Inputs)
	remove(function.Outputs)
}

func (s *Function) IsMethod() bool {
	return s.FunctionType != "event"
}

func (s *Function) SetAbiMethod(method *abi.Method) {
	s.abiMethod = method
}

func (s *Function) GetAbiMethod() (abiMethod *abi.Method, err error) {
	if s.abiMethod == nil {
		abiMethod, err = s.AbiMethodFromFunction()
		if err != nil {
			return
		}
		s.SetAbiMethod(abiMethod)
		return
	}
	return s.abiMethod, nil
}

func (s *Function) SetAbiEvent(event *abi.Event) {
	s.abiEvent = event
}

func (s *Function) GetAbiEvent() (abiEvent *abi.Event, err error) {
	if s.abiEvent == nil {
		abiEvent, err = s.AbiEventFromFunction()
		if err != nil {
			return
		}
		s.SetAbiEvent(abiEvent)
		return
	}
	return s.abiEvent, nil
}

// Normalize sets StateMutability from `payable` field. It is only useful when
// reading ABIs generated before Solidity 0.5.0, which use `payable` field:
// https://docs.soliditylang.org/en/develop/050-breaking-changes.html#command-line-and-json-interfaces
func (s *Function) Normalize() {
	// if StateMutability is already set, we don't have to do anything
	if s.StateMutability != "nonpayable" {
		return
	}
	if s.payable {
		s.StateMutability = "payable"
		return
	}
	s.StateMutability = "nonpayable"
}

// Pack encodes function call
func (s *Function) Pack(callArguments []any) (packed []byte, err error) {
	abiMethod, err := s.GetAbiMethod()
	if err != nil {
		return
	}
	packedArgs, err := abiMethod.Inputs.Pack(callArguments...)
	if err != nil {
		return
	}
	packed = abiMethod.ID
	packed = append(packed, packedArgs...)

	return
}

// SourceKnown marks a definition taken from the known set
const SourceKnown = "known"

// SourceAbi marks a definition taken from the contract's own ABI, from the ABI cache or downloaded
const SourceAbi = "abi"

// SourceBorrowed marks a definition taken from another contract's ABI, loaded earlier in the run:
// the decoding table is shared, so a contract can be decoded with a definition it never published.
// Its names are that other contract's, and which ABIs a run has loaded depends on what it decoded
// before.
const SourceBorrowed = "borrowed"

// SourceVerified marks a definition taken from the contract's own verified ABI (--strict)
const SourceVerified = "verified"

// SourceGuess marks a record decoded with a bare signature (a name and input types, no more)
// because nothing else decoded it: the name is a guess
const SourceGuess = "guess"

// SourceProxy marks a record aimed at a proxy and decoded with its implementation's ABI. Alone in
// default mode; appended to the source otherwise (verified-proxy).
const SourceProxy = "proxy"

// IsKnown says whether the definition came from the known set
func (s *Function) IsKnown() bool {
	return s.known
}

// MarkKnown records that the definition came from the known set
func (s *Function) MarkKnown() {
	s.known = true
}

// ExtraBytes are the bytes left at the end of the input or event data by a loose fit
func (s *Function) ExtraBytes() []byte {
	return s.extraBytes
}

// SetExtraBytes records the bytes a loose fit left at the end of the input or event data
func (s *Function) SetExtraBytes(extra []byte) {
	s.extraBytes = extra
}

// ExtraOutputBytes are the bytes left at the end of the output by a loose fit
func (s *Function) ExtraOutputBytes() []byte {
	return s.extraOutputBytes
}

// SetExtraOutputBytes records the bytes a loose fit left at the end of the output
func (s *Function) SetExtraOutputBytes(extra []byte) {
	s.extraOutputBytes = extra
}

// IsLoose says whether the definition fits the input or event data only with extra bytes left over
func (s *Function) IsLoose() bool {
	return len(s.extraBytes) > 0
}

// Source is where the definition came from; empty for the default (known) path
func (s *Function) Source() string {
	return s.source
}

// SetSource records where the definition came from
func (s *Function) SetSource(source string) {
	s.source = source
}

// EXISTING_CODE
