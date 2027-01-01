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

import { useEffect } from 'react';

import { I18n } from '@newcoze-arch/i18n';
import { useCommonConfigStore } from '@newcoze-foundation/global-store';

interface IDocTarget {
  zh: string;
  en: string;
}

const NODES_ZH = '/guide/modules/nodes';
const NODES_EN = '/en/guide/modules/nodes';
const CHATFLOWS_ZH = '/guide/modules/chatflows';
const CHATFLOWS_EN = '/en/guide/modules/chatflows';
const AUTH_ZH = '/api/authentication';
const AUTH_EN = '/en/api/authentication';

const LLM_TARGET: IDocTarget = {
  zh: `${NODES_ZH}#大模型节点-llm-类型-3`,
  en: `${NODES_EN}#llm-node-大模型-type-3`,
};
const OUT_END_TARGET: IDocTarget = {
  zh: `${NODES_ZH}#中途输出与结束-输出节点-13-vs-结束节点-2`,
  en: `${NODES_EN}#mid-flow-output-vs-final-end-output-13-vs-end-2`,
};
const DB_TARGET: IDocTarget = {
  zh: `${NODES_ZH}#数据库节点-类型-42-43-44-46-12`,
  en: `${NODES_EN}#database-nodes-types-42-43-44-46-12`,
};
const CHAT_SESSION_TARGET: IDocTarget = {
  zh: `${CHATFLOWS_ZH}#开始节点的系统变量与多轮记忆`,
  en: `${CHATFLOWS_EN}#start-node-system-variables-multi-turn-memory`,
};
const KNOWLEDGE_TARGET: IDocTarget = {
  zh: '/guide/modules/knowledge',
  en: '/en/guide/modules/knowledge',
};
const API_AUTH_TARGET: IDocTarget = {
  zh: `${AUTH_ZH}#bearer-token-请求头`,
  en: `${AUTH_EN}#bearer-token-header`,
};

const DOC_LINK_MAP: Record<string, IDocTarget> = {
  llm: LLM_TARGET,
  llm_node: LLM_TARGET,
  code_node: {
    zh: `${NODES_ZH}#代码节点-code-类型-5`,
    en: `${NODES_EN}#code-node-代码-type-5`,
  },
  plugin_node: {
    zh: `${NODES_ZH}#mcp-工具节点-mcp-工具-类型-4`,
    en: `${NODES_EN}#mcp-tool-node-mcp-工具-type-4`,
  },
  knowledge_node: {
    zh: `${NODES_ZH}#知识库检索节点-knowledge-retrieval-类型-6`,
    en: `${NODES_EN}#knowledge-retrieval-node-知识库检索-type-6`,
  },
  knowledge: KNOWLEDGE_TARGET,
  knowledge_overview: KNOWLEDGE_TARGET,
  workflow_node: {
    zh: `${NODES_ZH}#子工作流节点-工作流-类型-9`,
    en: `${NODES_EN}#sub-workflow-工作流-type-9`,
  },
  variable_merge_node: {
    zh: `${NODES_ZH}#变量聚合-variable-merge-类型-32`,
    en: `${NODES_EN}#variable-merge-变量聚合-type-32`,
  },
  condition_node: {
    zh: `${NODES_ZH}#选择器-selector-condition-类型-8`,
    en: `${NODES_EN}#condition-selector-选择器-type-8`,
  },
  intent_recognition_node: {
    zh: `${NODES_ZH}#意图识别-intent-recognition-类型-22`,
    en: `${NODES_EN}#intent-recognition-意图识别-type-22`,
  },
  loop_node: {
    zh: `${NODES_ZH}#循环-loop-类型-21`,
    en: `${NODES_EN}#loop-循环-type-21`,
  },
  batch_node: {
    zh: `${NODES_ZH}#批处理-batch-类型-28`,
    en: `${NODES_EN}#batch-批处理-type-28`,
  },
  input_node: {
    zh: `${NODES_ZH}#输入节点-input-类型-30-与中断恢复`,
    en: `${NODES_EN}#input-node-输入-type-30-interrupt-resume`,
  },
  message_node: OUT_END_TARGET,
  end_node: OUT_END_TARGET,
  start_end_node: OUT_END_TARGET,
  start_node: {
    zh: `${NODES_ZH}#内置节点-不在添加节点列表中`,
    en: `${NODES_EN}#built-in-nodes-not-in-the-add-node-palette`,
  },
  question_node: {
    zh: `${CHATFLOWS_ZH}#对话流中断与恢复-conversation-chat-requires-action`,
    en: `${CHATFLOWS_EN}#chatflow-interrupts-resume-conversation-chat-requires-action`,
  },
  database_insert_node: DB_TARGET,
  database_update_node: DB_TARGET,
  database_select_node: DB_TARGET,
  database_delete_node: DB_TARGET,
  database_sql_node: DB_TARGET,
  clear_conversation_history: CHAT_SESSION_TARGET,
  create_conversation: CHAT_SESSION_TARGET,
  query_message_list: CHAT_SESSION_TARGET,
  edit_conversation: CHAT_SESSION_TARGET,
  delete_conversation: CHAT_SESSION_TARGET,
  query_conversation_list: CHAT_SESSION_TARGET,
  query_conversation_history: CHAT_SESSION_TARGET,
  create_message: CHAT_SESSION_TARGET,
  edit_message: CHAT_SESSION_TARGET,
  delete_message: CHAT_SESSION_TARGET,
  newcoze_api_overview: API_AUTH_TARGET,
  authentication: API_AUTH_TARGET,
};

const parseDocSlug = (pathname: string) => {
  const withoutPrefix = pathname.replace(/^\/(open\/docs|docs)/, '');
  const segment = withoutPrefix
    .replace(/^\/+/, '')
    .replace(/^(developer_guides|guides|en_guides)\//, '')
    .replace(/\/+$/, '')
    .replace(/\.html$/i, '');
  return segment.toLowerCase();
};

const fetchDocsUrl = async () => {
  const cached = useCommonConfigStore.getState().commonConfigs.docsUrl;
  if (cached) {
    return cached;
  }
  try {
    const res = await fetch('/api/config/public', { credentials: 'include' });
    const payload = res.ok ? await res.json() : null;
    return payload?.data?.docs_url || '';
  } catch {
    return '';
  }
};

const Redirect = () => {
  useEffect(() => {
    if (location.pathname === '/information/auth/success') {
      location.replace(
        `https://www.newcoze.com${location.pathname}${location.search}${location.hash}`,
      );
      return;
    }

    const params = new URLSearchParams(location.search);
    const isEn =
      params.get('_lang') === 'en' ||
      location.pathname.includes('/en_guides/') ||
      Boolean(I18n.language?.toLowerCase().startsWith('en'));
    const target = DOC_LINK_MAP[parseDocSlug(location.pathname)];

    fetchDocsUrl().then(docsUrl => {
      if (!docsUrl) {
        location.replace('/');
        return;
      }
      const base = docsUrl.replace(/\/+$/, '');
      const rel = target
        ? isEn
          ? target.en
          : target.zh
        : isEn
          ? '/en/'
          : '/';
      location.replace(`${base}${rel}`);
    });
  }, []);

  return null;
};

export default Redirect;
