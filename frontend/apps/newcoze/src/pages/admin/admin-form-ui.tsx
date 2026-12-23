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

import type { ReactNode } from 'react';

/**
 * Shared layout primitives for the admin configuration pages.
 *
 * The pages deliberately avoid wrapping form controls in a bordered "card":
 * inputs already carry their own border, and nesting them inside another
 * rounded box produced an awkward double-frame look.
 *
 * Every field is rendered as its own row (label on the left, control on the
 * right) separated by a hairline. Two controls are never squeezed into the
 * same row, so nothing looks glued together.
 *
 * The shell always fills the whole main area (no max width), and the control
 * column of a field is a flexible column: it shrinks when the viewport gets
 * narrower instead of pushing the control onto a second line, and it grows
 * when there is spare room so the page never ends with a big empty margin.
 */

/**
 * Width of the label column of a setting row. The class name has to stay a
 * literal, the Tailwind scanner cannot resolve a template string.
 */
const ADMIN_LABEL_WIDTH = 'w-[260px]';

export const AdminPageShell = ({
  title,
  description,
  extra,
  children,
}: {
  title: string;
  description: ReactNode;
  /** Action rendered on the right side of the page title. */
  extra?: ReactNode;
  children: ReactNode;
}) => (
  <div className="flex flex-col gap-[16px] w-full min-w-0 pb-[24px]">
    <div className="flex items-center justify-between gap-[16px]">
      <div className="min-w-0">
        <h1 className="text-[22px] font-semibold coz-fg-plus m-0">
          {title}
        </h1>
        <p className="text-[13px] coz-fg-secondary mt-[4px] mb-0 max-w-[760px]">
          {description}
        </p>
      </div>
      {extra ? <div className="shrink-0">{extra}</div> : null}
    </div>
    {children}
  </div>
);

export const AdminFormSection = ({
  title,
  description,
  children,
  divided = true,
}: {
  title?: string;
  description?: ReactNode;
  children: ReactNode;
  divided?: boolean;
}) => (
  <section
    data-divided={divided}
    className="flex flex-col gap-[8px] rounded-[12px] border border-solid coz-stroke-primary coz-bg-max px-[20px] py-[16px]"
  >
    {title ? (
      <div className="mb-[4px] pb-[12px] border-0 border-b-[1px] border-solid coz-stroke-primary">
        <div className="text-[15px] font-semibold leading-[22px] coz-fg-plus">
          {title}
        </div>
        {description ? (
          <div className="text-[12px] leading-[18px] coz-fg-secondary mt-[4px]">
            {description}
          </div>
        ) : null}
      </div>
    ) : null}
    {children}
  </section>
);

/**
 * A vertical list of fields. Every child takes a full row so that no two
 * controls end up squeezed next to each other.
 */
export const AdminFieldGrid = ({
  children,
  columns = 2,
}: {
  children: ReactNode;
  columns?: 1 | 2;
}) => (
  <div
    className={`flex flex-col ${
      columns === 1 ? 'gap-0' : 'gap-0'
    }`}
  >
    {children}
  </div>
);

/**
 * A single setting row: the label (and its hint) sits in a fixed width
 * column on the left, the control in a flexible column on the right.
 *
 * The row never wraps: the label column keeps its width and the control
 * column shrinks (`min-w-0`) so a long value or a wide control is squeezed
 * into the remaining space instead of dropping to a second line.
 *
 * `layout="stacked"` renders the label above the control, which is used for
 * long text inputs such as URLs or key/value lists.
 */
export const AdminField = ({
  label,
  hint,
  required,
  full,
  layout = 'inline',
  children,
}: {
  label: ReactNode;
  hint?: ReactNode;
  required?: boolean;
  /** Kept for compatibility: a stacked field spans the whole row. */
  full?: boolean;
  layout?: 'inline' | 'stacked';
  children: ReactNode;
}) => {
  const labelNode = (
    <div
      className={
        layout === 'inline'
          ? `${ADMIN_LABEL_WIDTH} shrink-0 flex flex-col gap-[2px]`
          : 'flex flex-col gap-[2px]'
      }
    >
      <div className="text-[13px] font-medium leading-[20px] coz-fg-primary flex items-center gap-[4px]">
        <span>{label}</span>
        {required ? <span className="text-[#F53F3F]">*</span> : null}
      </div>
      {hint ? (
        <div className="text-[12px] leading-[18px] coz-fg-secondary">{hint}</div>
      ) : null}
    </div>
  );

  const controlNode = (
    <div
      className={
        layout === 'inline'
          ? 'flex-1 min-w-0 flex items-center'
          : 'w-full min-w-0'
      }
    >
      {children}
    </div>
  );

  return (
    <div
      className={`flex gap-[24px] py-[14px] border-0 border-b-[1px] border-solid coz-stroke-primary last:border-b-0 ${
        layout === 'inline' ? 'items-start flex-nowrap' : 'flex-col'
      }`}
    >
      {labelNode}
      {controlNode}
    </div>
  );
};

export const AdminFormActions = ({
  children,
  extra,
}: {
  children: ReactNode;
  extra?: ReactNode;
}) => (
  <div className="flex items-center justify-between gap-[12px] pt-[4px]">
    <div className="flex items-center gap-[12px]">{children}</div>
    {extra ? <div>{extra}</div> : null}
  </div>
);
