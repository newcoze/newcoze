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

package impl

import (
	"fmt"

	"github.com/newcoze/newcoze/backend/infra/eventbus"
	eventbuspostgres "github.com/newcoze/newcoze/backend/infra/eventbus/impl/postgres"
	"github.com/newcoze/newcoze/backend/types/consts"
)

type (
	Producer        = eventbus.Producer
	ConsumerService = eventbus.ConsumerService
	ConsumerHandler = eventbus.ConsumerHandler
	ConsumerOpt     = eventbus.ConsumerOpt
	Message         = eventbus.Message
)

type consumerServiceImpl struct{}

func NewConsumerService() ConsumerService {
	return &consumerServiceImpl{}
}

func DefaultSVC() ConsumerService {
	return eventbus.GetDefaultSVC()
}

// PostgreSQL is the sole event bus backend.
func (consumerServiceImpl) RegisterConsumer(nameServer, topic, group string, consumerHandler eventbus.ConsumerHandler, opts ...eventbus.ConsumerOpt) error {
	return eventbuspostgres.RegisterConsumer(nil, nameServer, topic, group, consumerHandler, opts...)
}

func NewProducer(nameServer, topic, group string, retries int) (eventbus.Producer, error) {
	return eventbuspostgres.NewProducerWithRetries(nil, topic, group, retries)
}

func InitResourceEventBusProducer() (eventbus.Producer, error) {
	resourceEventBusProducer, err := NewProducer("",
		consts.RMQTopicResource, consts.RMQConsumeGroupResource, 1)
	if err != nil {
		return nil, fmt.Errorf("init resource producer failed, err=%w", err)
	}

	return resourceEventBusProducer, nil
}

func InitAppEventProducer() (eventbus.Producer, error) {
	appEventProducer, err := NewProducer("", consts.RMQTopicApp, consts.RMQConsumeGroupApp, 1)
	if err != nil {
		return nil, fmt.Errorf("init app event producer failed, err=%w", err)
	}

	return appEventProducer, nil
}

func InitKnowledgeEventBusProducer() (eventbus.Producer, error) {
	knowledgeProducer, err := NewProducer("", consts.RMQTopicKnowledge, consts.RMQConsumeGroupKnowledge, 0)
	if err != nil {
		return nil, fmt.Errorf("init knowledge producer failed, err=%w", err)
	}

	return knowledgeProducer, nil
}
