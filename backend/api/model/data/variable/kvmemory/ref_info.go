/*
 * Copyright 2026 newcoze Authors
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package kvmemory

import (
	"fmt"

	"github.com/apache/thrift/lib/go/thrift"
)

// RefType represents the reference target type for KV memory items.
type RefType int64

const (
	RefType_NoRef     RefType = 0
	RefType_Bot       RefType = 1
	RefType_ChatGroup RefType = 2
)

// RefInfo is kept local to kvmemory after removing api/model/data/database/table.
type RefInfo struct {
	RefType RefType `thrift:"ref_type,1" form:"ref_type" json:"ref_type" query:"ref_type"`
	RefID   string  `thrift:"ref_id,2" form:"ref_id" json:"ref_id" query:"ref_id"`
}

func NewRefInfo() *RefInfo { return &RefInfo{} }

func (p *RefInfo) InitDefault() {}

func (p *RefInfo) GetRefType() RefType { return p.RefType }

func (p *RefInfo) GetRefID() string { return p.RefID }

func (p *RefInfo) Read(iprot thrift.TProtocol) error {
	if _, err := iprot.ReadStructBegin(); err != nil {
		return err
	}
	for {
		_, fieldTypeId, fieldId, err := iprot.ReadFieldBegin()
		if err != nil {
			return err
		}
		if fieldTypeId == thrift.STOP {
			break
		}
		switch fieldId {
		case 1:
			if fieldTypeId == thrift.I32 {
				v, err := iprot.ReadI32()
				if err != nil {
					return err
				}
				p.RefType = RefType(v)
			} else if err := iprot.Skip(fieldTypeId); err != nil {
				return err
			}
		case 2:
			if fieldTypeId == thrift.STRING {
				v, err := iprot.ReadString()
				if err != nil {
					return err
				}
				p.RefID = v
			} else if err := iprot.Skip(fieldTypeId); err != nil {
				return err
			}
		default:
			if err := iprot.Skip(fieldTypeId); err != nil {
				return err
			}
		}
		if err := iprot.ReadFieldEnd(); err != nil {
			return err
		}
	}
	return iprot.ReadStructEnd()
}

func (p *RefInfo) Write(oprot thrift.TProtocol) error {
	if err := oprot.WriteStructBegin("RefInfo"); err != nil {
		return err
	}
	if p != nil {
		if err := oprot.WriteFieldBegin("ref_type", thrift.I32, 1); err != nil {
			return err
		}
		if err := oprot.WriteI32(int32(p.RefType)); err != nil {
			return err
		}
		if err := oprot.WriteFieldEnd(); err != nil {
			return err
		}
		if err := oprot.WriteFieldBegin("ref_id", thrift.STRING, 2); err != nil {
			return err
		}
		if err := oprot.WriteString(p.RefID); err != nil {
			return err
		}
		if err := oprot.WriteFieldEnd(); err != nil {
			return err
		}
	}
	if err := oprot.WriteFieldStop(); err != nil {
		return err
	}
	return oprot.WriteStructEnd()
}

func (p *RefInfo) String() string {
	if p == nil {
		return "<nil>"
	}
	return fmt.Sprintf("RefInfo(%+v)", *p)
}
