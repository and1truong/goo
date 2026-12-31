// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build goexperiment.jsonv2

package json

import (
	"reflect"
	"strconv"

	"encoding/json/internal/jsonflags"
	"encoding/json/internal/jsonopts"
	"encoding/json/internal/jsonwire"
	"encoding/json/jsontext"
)

// This file calls the codecs that the compiler generates for @derive(JSON).
// (See cmd/compile/internal/noder/derive_json.go.)
//
// A derived codec is only a faster way of doing what the reflection-based
// struct arshaler does with default options. It is used only when
//
//   - the methods were derived for this very type: methods promoted from an
//     embedded field are ignored, so embedding a derived type behaves like
//     embedding any other struct;
//   - no option changes how a struct or its fields are encoded; and
//   - the type has no hand-written marshal or unmarshal methods.
//
// Otherwise the reflection-based arshaler is used.

type derivedMarshaler interface {
	DeriveMarshalJSONTo(*jsontext.Encoder) error
}

type derivedUnmarshaler interface {
	DeriveUnmarshalJSONFrom(*jsontext.Decoder) error
}

// derivedFallbackFlags are the options that derived codecs do not implement.
const derivedFallbackFlags = (jsonflags.AllArshalV2Flags | jsonflags.AllArshalV1Flags) &^ jsonflags.Deterministic

// hasDerivedCodec reports whether t is a struct with codecs derived for it,
// as opposed to codecs promoted from an embedded field.
func hasDerivedCodec(t reflect.Type) bool {
	if t.Kind() != reflect.Struct {
		return false
	}
	pt := reflect.PointerTo(t)
	// The result type of the marker method names the type it was derived for.
	m, ok := pt.MethodByName("DeriveJSONFor")
	return ok && m.Type.NumIn() == 1 && m.Type.NumOut() == 1 && m.Type.Out(0) == pt
}

func makeDerivedMarshaler(fncs *marshaler, t reflect.Type) *marshaler {
	if !hasDerivedCodec(t) || !reflect.PointerTo(t).Implements(reflect.TypeFor[derivedMarshaler]()) {
		return fncs
	}
	prevMarshal := fncs.fnc
	fncs.fnc = func(enc *jsontext.Encoder, va maybeAddressableValue, mo *jsonopts.Struct) error {
		if mo.Flags.Get(derivedFallbackFlags) {
			return prevMarshal(enc, va, mo)
		}
		err := va.typeAssertInterface[derivedMarshaler](true).DeriveMarshalJSONTo(enc)
		if err != nil && !isSemanticError(err) && !export.IsIOError(err) {
			err = newMarshalErrorBefore(enc, t, err)
		}
		return err
	}
	return fncs
}

func makeDerivedUnmarshaler(fncs *unmarshaler, t reflect.Type) *unmarshaler {
	if !hasDerivedCodec(t) || !reflect.PointerTo(t).Implements(reflect.TypeFor[derivedUnmarshaler]()) {
		return fncs
	}
	prevUnmarshal := fncs.fnc
	fncs.fnc = func(dec *jsontext.Decoder, va alwaysAddressableValue, uo *jsonopts.Struct) error {
		// Derived codecs only read objects. Leave null and the errors
		// for other kinds to the reflection-based arshaler.
		if uo.Flags.Get(derivedFallbackFlags) || dec.PeekKind() != '{' {
			return prevUnmarshal(dec, va, uo)
		}
		return va.Addr().Interface().(derivedUnmarshaler).DeriveUnmarshalJSONFrom(dec)
	}
	return fncs
}

// The Derived functions are for use by the code generated for @derive(JSON)
// only. They give it the shortcuts that the struct arshaler takes: member
// names are unique by construction, so the encoder does not track them.
// Generated code only runs when [derivedFallbackFlags] are unset.

// DerivedBeginObject writes the start of a derived object.
func DerivedBeginObject(enc *jsontext.Encoder) error {
	if err := enc.WriteToken(jsontext.BeginObject); err != nil {
		return err
	}
	export.Encoder(enc).Tokens.Last.DisableNamespace()
	return nil
}

// DerivedName writes a member name. The name must be valid UTF-8 without
// quotes, backslashes or control characters, and unique within the object.
func DerivedName(enc *jsontext.Encoder, name string) {
	xe := export.Encoder(enc)
	b := xe.Buf
	if xe.Tokens.Last.Length() > 0 {
		b = append(b, ',')
		if xe.Flags.Get(jsonflags.SpaceAfterComma) {
			b = append(b, ' ')
		}
	}
	if xe.Flags.Get(jsonflags.Multiline) {
		b = xe.AppendIndent(b, xe.Tokens.NeedIndent('"'))
	}
	n0 := len(b)
	if xe.Flags.Get(jsonflags.AnyEscape) {
		b, _ = jsonwire.AppendQuote(b, []byte(name), &xe.Flags)
	} else {
		b = append(append(append(b, '"'), name...), '"')
	}
	xe.CommitBuffer(b)
	xe.Names.ReplaceLastQuotedOffset(n0)
	xe.Tokens.Last.Increment()
}

// DerivedString writes a string value.
func DerivedString(enc *jsontext.Encoder, s string) error {
	xe := export.Encoder(enc)
	if !xe.Flags.Get(jsonflags.AnyWhitespace) {
		b := xe.Tokens.MayAppendDelim(xe.Buf, '"')
		b, err := jsonwire.AppendQuote(b, []byte(s), &xe.Flags)
		if err == nil {
			return commitDerivedValue(enc, b)
		}
		// Invalid UTF-8: let WriteToken report it.
	}
	return enc.WriteToken(jsontext.String(s))
}

// DerivedBool writes a boolean value.
func DerivedBool(enc *jsontext.Encoder, v bool) error {
	xe := export.Encoder(enc)
	if xe.Flags.Get(jsonflags.AnyWhitespace) {
		return enc.WriteToken(jsontext.Bool(v))
	}
	return commitDerivedValue(enc, strconv.AppendBool(xe.Tokens.MayAppendDelim(xe.Buf, 't'), v))
}

// DerivedInt writes a signed integer value.
func DerivedInt(enc *jsontext.Encoder, v int64) error {
	xe := export.Encoder(enc)
	if xe.Flags.Get(jsonflags.AnyWhitespace) {
		return enc.WriteToken(jsontext.Int(v))
	}
	return commitDerivedValue(enc, strconv.AppendInt(xe.Tokens.MayAppendDelim(xe.Buf, '0'), v, 10))
}

// DerivedUint writes an unsigned integer value.
func DerivedUint(enc *jsontext.Encoder, v uint64) error {
	xe := export.Encoder(enc)
	if xe.Flags.Get(jsonflags.AnyWhitespace) {
		return enc.WriteToken(jsontext.Uint(v))
	}
	return commitDerivedValue(enc, strconv.AppendUint(xe.Tokens.MayAppendDelim(xe.Buf, '0'), v, 10))
}

func commitDerivedValue(enc *jsontext.Encoder, b []byte) error {
	xe := export.Encoder(enc)
	xe.CommitBuffer(b)
	xe.Tokens.Last.Increment()
	if xe.NeedFlush() {
		return xe.Flush()
	}
	return nil
}

// DerivedReadObject reads the start of a derived object.
func DerivedReadObject(dec *jsontext.Decoder) error {
	if _, err := dec.ReadToken(); err != nil {
		return err
	}
	export.Decoder(dec).Tokens.Last.DisableNamespace()
	return nil
}

// DerivedReadName reads a member name. The result is only valid until the
// next read. The caller detects duplicates with [DerivedDuplicate] and
// [DerivedSkipUnknown].
func DerivedReadName(dec *jsontext.Decoder) ([]byte, error) {
	var flags jsonwire.ValueFlags
	val, err := export.Decoder(dec).ReadValue(&flags)
	if err != nil {
		return nil, err
	}
	return jsonwire.UnquoteMayCopy(val, flags.IsVerbatim()), nil
}

// DerivedDuplicate is called for a known member name that was already read.
func DerivedDuplicate(dec *jsontext.Decoder, name []byte) error {
	if export.Decoder(dec).Flags.Get(jsonflags.AllowDuplicateNames) {
		return nil
	}
	return newDuplicateNameError(dec.StackPointer(), nil, dec.InputOffset()-int64(len(name)+2))
}

// DerivedSkipUnknown skips the value of an unknown member.
func DerivedSkipUnknown(dec *jsontext.Decoder, name []byte) error {
	xd := export.Decoder(dec)
	if !xd.Flags.Get(jsonflags.AllowDuplicateNames) && !xd.Namespaces.Last().InsertUnquoted(name) {
		return DerivedDuplicate(dec, name)
	}
	return dec.SkipValue()
}

// DerivedReadString reads a string or null into p.
func DerivedReadString(dec *jsontext.Decoder, p *string) error {
	xd := export.Decoder(dec)
	var flags jsonwire.ValueFlags
	val, err := xd.ReadValue(&flags)
	if err != nil {
		return err
	}
	switch val.Kind() {
	case 'n':
		*p = ""
		return nil
	case '"':
		if xd.StringCache == nil {
			xd.StringCache = new(stringCache)
		}
		*p = makeString(xd.StringCache, jsonwire.UnquoteMayCopy(val, flags.IsVerbatim()))
		return nil
	}
	return newUnmarshalErrorAfter(dec, reflect.TypeFor[string](), nil)
}

// DerivedReadBool reads a boolean or null into p.
func DerivedReadBool(dec *jsontext.Decoder, p *bool) error {
	tok, err := dec.ReadToken()
	if err != nil {
		return err
	}
	switch tok.Kind() {
	case 'n':
		*p = false
		return nil
	case 't', 'f':
		*p = tok.Bool()
		return nil
	}
	return newUnmarshalErrorAfterWithSkipping(dec, reflect.TypeFor[bool](), nil)
}
