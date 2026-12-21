/*
 * Copyright 2025 coze-dev Authors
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

package execute

import (
	"errors"
	"io"
	"sync"

	"github.com/cloudwego/eino/schema"

	"github.com/newcoze/newcoze/backend/domain/workflow/entity"
)

type StreamContainer struct {
	sw         *schema.StreamWriter[*entity.Message]
	subStreams chan *schema.StreamReader[*entity.Message]
	wg         sync.WaitGroup
}

func NewStreamContainer(sw *schema.StreamWriter[*entity.Message]) *StreamContainer {
	sc := &StreamContainer{
		sw:         sw,
		subStreams: make(chan *schema.StreamReader[*entity.Message]),
	}
	sc.wg.Add(1)
	return sc
}

func (sc *StreamContainer) AddChild(sr *schema.StreamReader[*entity.Message]) {
	sc.wg.Add(1)
	sc.subStreams <- sr
}

func (sc *StreamContainer) PipeAll() {
	for sr := range sc.subStreams {
		go func(sr *schema.StreamReader[*entity.Message]) {
			defer sr.Close()
			defer sc.wg.Done()

			for {
				msg, err := sr.Recv()
				if err != nil {
					if errors.Is(err, io.EOF) {
						return
					}
					sc.sw.Send(msg, err)
					return
				}

				sc.sw.Send(msg, nil)
			}
		}(sr)
	}
}

func (sc *StreamContainer) Done() {
	sc.wg.Done()
	sc.wg.Wait()
	close(sc.subStreams)
	sc.sw.Close()
}
