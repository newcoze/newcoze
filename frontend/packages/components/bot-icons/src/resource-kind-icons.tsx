/*
 * Copyright 2026 newcoze Authors
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 */

import type { CSSProperties, SVGProps } from 'react';

export type ResourceIconKind =
  | 'chatflows'
  | 'workflows'
  | 'knowledge'
  | 'mcp'
  | 'skills'
  | 'files'
  | 'databases';

const DEFAULT_RESOURCE_ICON_NAMES = [
  'default_workflow_icon.png',
  'plugin_default_icon.png',
  'default_dataset_icon.png',
  'default_database_icon.png',
  'icon-workflow.jpg',
  'icon-plugin.jpg',
];

export const isDefaultResourceIcon = (
  iconUri?: string,
  iconUrl?: string,
): boolean => {
  const candidates = [iconUri || '', (iconUrl || '').split('?')[0]];
  return candidates.some(value => {
    const normalized = value.replace(/\\/g, '/');
    return DEFAULT_RESOURCE_ICON_NAMES.some(
      name => normalized.endsWith(`/${name}`) || normalized === name,
    );
  });
};

type GlyphProps = SVGProps<SVGSVGElement> & { size?: number | string };

const GlyphSvg = ({ size = 20, children, ...props }: GlyphProps) => (
  <svg
    width={size}
    height={size}
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    strokeWidth={1.8}
    strokeLinecap="round"
    strokeLinejoin="round"
    aria-hidden="true"
    {...props}
  >
    {children}
  </svg>
);

/** Conversation bubbles with typing dots (distinct from refresh arrows). */
export const IconResourceChatflow = (props: GlyphProps) => (
  <GlyphSvg {...props}>
    <path d="M13 3.5h5.5A2.5 2.5 0 0 1 21 6v5.5a2.5 2.5 0 0 1-2.5 2.5H18l-2 2v-2h-.5" />
    <path d="M3 10.5A2.5 2.5 0 0 1 5.5 8h8A2.5 2.5 0 0 1 16 10.5v4A2.5 2.5 0 0 1 13.5 17H9l-3 3v-3H5.5A2.5 2.5 0 0 1 3 14.5v-4Z" />
    <path d="M7.2 12.5h.01M10 12.5h.01M12.8 12.5h.01" strokeWidth={2.6} />
  </GlyphSvg>
);

/** Directed branching graph: three orchestrated nodes and links. */
export const IconResourceWorkflow = (props: GlyphProps) => (
  <GlyphSvg {...props}>
    <rect x="3" y="3.5" width="5.5" height="5" rx="1.2" />
    <rect x="3" y="15.5" width="5.5" height="5" rx="1.2" />
    <rect x="16" y="9.5" width="5" height="5" rx="1.2" />
    <path d="M8.5 6h2.5a3 3 0 0 1 3 3v1.5M8.5 18h2.5a3 3 0 0 0 3-3v-1.5" />
    <path d="m12.5 8.5 1.5 1.5 1.5-1.5" />
  </GlyphSvg>
);

/** Library book with a bookmark and reference lines. */
export const IconResourceKnowledge = (props: GlyphProps) => (
  <GlyphSvg {...props}>
    <path d="M4 4.5A1.5 1.5 0 0 1 5.5 3H19a1 1 0 0 1 1 1v14.5a1.5 1.5 0 0 1-1.5 1.5H5.5A1.5 1.5 0 0 1 4 18.5v-14Z" />
    <path d="M4 17.5h16" />
    <path d="M8 3v7l2.5-2 2.5 2V3" />
    <path d="M8 13h7" />
  </GlyphSvg>
);

/** Electrical plug for MCP (distinct from the LLM CPU chip icon). */
export const IconResourceMcp = (props: GlyphProps) => (
  <GlyphSvg {...props}>
    <path d="M8.5 2.5v4.5M15.5 2.5v4.5" />
    <path d="M5.5 7h13v3.5a6.5 6.5 0 0 1-13 0V7Z" />
    <path d="M12 17v4.5" />
  </GlyphSvg>
);

/** Graduation cap for Skills. */
export const IconResourceSkill = (props: GlyphProps) => (
  <GlyphSvg {...props}>
    <path d="m12 3.2 9.8 4.8L12 12.8 2.2 8 12 3.2Z" />
    <path d="M6 10.2v5.3c0 1.6 2.7 2.8 6 2.8s6-1.2 6-2.8v-5.3" />
    <path d="M21.8 8v5.5" />
  </GlyphSvg>
);

/** Shared read-only folder with a file sheet motif. */
export const IconResourceFiles = (props: GlyphProps) => (
  <GlyphSvg {...props}>
    <path d="M3 6.5A1.5 1.5 0 0 1 4.5 5h4l2 2H19.5A1.5 1.5 0 0 1 21 8.5v9a1.5 1.5 0 0 1-1.5 1.5h-15A1.5 1.5 0 0 1 3 17.5v-11Z" />
    <path d="M7 12h6M7 15h4" />
  </GlyphSvg>
);

export const IconResourceDatabases = (props: GlyphProps) => (
  <GlyphSvg {...props}>
    <ellipse cx="12" cy="5.5" rx="7.5" ry="2.8" />
    <path d="M4.5 5.5v13c0 1.55 3.36 2.8 7.5 2.8s7.5-1.25 7.5-2.8v-13" />
    <path d="M4.5 12c0 1.55 3.36 2.8 7.5 2.8s7.5-1.25 7.5-2.8" />
  </GlyphSvg>
);

const GLYPHS = {
  chatflows: IconResourceChatflow,
  workflows: IconResourceWorkflow,
  knowledge: IconResourceKnowledge,
  mcp: IconResourceMcp,
  skills: IconResourceSkill,
  files: IconResourceFiles,
  databases: IconResourceDatabases,
};

const BADGE_TONES: Record<ResourceIconKind, { bg: string; fg: string }> = {
  chatflows: { bg: '#E8F6F4', fg: '#0F766E' },
  workflows: { bg: '#EBF1FF', fg: '#2B5CFF' },
  knowledge: { bg: '#F2EEFF', fg: '#6D4AFF' },
  mcp: { bg: '#E7F6FC', fg: '#0284C7' },
  skills: { bg: '#FFF3DF', fg: '#C56A08' },
  files: { bg: '#FFF0E8', fg: '#EA580C' },
  databases: { bg: '#EAF8EF', fg: '#16803C' },
};

export const ResourceKindGlyph = ({
  kind,
  ...props
}: { kind: ResourceIconKind } & GlyphProps) => {
  const Glyph = GLYPHS[kind] || IconResourceKnowledge;
  return <Glyph {...props} />;
};

export interface ResourceObjectIconProps {
  kind: ResourceIconKind;
  iconUri?: string;
  iconUrl?: string;
  size?: number;
  className?: string;
  style?: CSSProperties;
  alt?: string;
}

export const DEFAULT_WORKFLOW_ICON_URL =
  '/api/default_icon/workflow_icon/icon-workflow.jpg';

const tileSvgUri = (bg: string, inner: string): string => {
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="48" height="48" viewBox="0 0 24 24"><rect width="24" height="24" rx="4.5" fill="${bg}"/><g fill="none" stroke="#fff" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">${inner}</g></svg>`;
  return `data:image/svg+xml;charset=utf-8,${encodeURIComponent(svg)}`;
};

/** Image-friendly icon URLs for node templates, canvas nodes and skill tags. */
export const CHATFLOW_NODE_ICON_URI = tileSvgUri(
  '#0F766E',
  '<path d="M13 3.5h5.5A2.5 2.5 0 0 1 21 6v5.5a2.5 2.5 0 0 1-2.5 2.5H18l-2 2v-2h-.5"/><path d="M3 10.5A2.5 2.5 0 0 1 5.5 8h8A2.5 2.5 0 0 1 16 10.5v4A2.5 2.5 0 0 1 13.5 17H9l-3 3v-3H5.5A2.5 2.5 0 0 1 3 14.5v-4Z"/><path d="M7.2 12.5h.01M10 12.5h.01M12.8 12.5h.01" stroke-width="2.6"/>',
);

export const MCP_PLUG_ICON_URI = tileSvgUri(
  '#0284C7',
  '<path d="M8.5 2.5v4.5M15.5 2.5v4.5"/><path d="M5.5 7h13v3.5a6.5 6.5 0 0 1-13 0V7Z"/><path d="M12 17v4.5"/>',
);

export const SKILL_NODE_ICON_URI = tileSvgUri(
  '#C56A08',
  '<path d="m12 3.2 9.8 4.8L12 12.8 2.2 8 12 3.2Z"/><path d="M6 10.2v5.3c0 1.6 2.7 2.8 6 2.8s6-1.2 6-2.8v-5.3"/><path d="M21.8 8v5.5"/>',
);

export const resolveResourceIconUrl = (
  kind: ResourceIconKind,
  iconUrl?: string,
): string => {
  if (kind === 'workflows') {
    return iconUrl || DEFAULT_WORKFLOW_ICON_URL;
  }
  if (iconUrl && !isDefaultResourceIcon(undefined, iconUrl)) {
    return iconUrl;
  }
  switch (kind) {
    case 'mcp':
      return MCP_PLUG_ICON_URI;
    case 'chatflows':
      return CHATFLOW_NODE_ICON_URI;
    case 'skills':
      return SKILL_NODE_ICON_URI;
    default:
      return iconUrl || DEFAULT_WORKFLOW_ICON_URL;
  }
};

/**
 * Object icon with a type-specific default. Workflows keep their original
 * workflow icon image; user-uploaded non-default images are also preserved.
 */
export const ResourceObjectIcon = ({
  kind,
  iconUri,
  iconUrl,
  size = 32,
  className = '',
  style,
  alt = '',
}: ResourceObjectIconProps) => {
  const showImage =
    kind === 'workflows' ||
    Boolean(iconUrl && !isDefaultResourceIcon(iconUri, iconUrl));
  const tone = BADGE_TONES[kind] || BADGE_TONES.knowledge;

  if (showImage) {
    return (
      <img
        src={iconUrl || DEFAULT_WORKFLOW_ICON_URL}
        alt={alt}
        data-resource-icon={kind}
        className={className}
        style={{
          width: size,
          height: size,
          borderRadius: Math.max(6, Math.round(size * 0.26)),
          objectFit: 'cover',
          flexShrink: 0,
          ...style,
        }}
      />
    );
  }

  return (
    <span
      className={className}
      data-resource-icon={kind}
      style={{
        width: size,
        height: size,
        borderRadius: Math.max(6, Math.round(size * 0.26)),
        backgroundColor: tone.bg,
        color: tone.fg,
        display: 'inline-flex',
        alignItems: 'center',
        justifyContent: 'center',
        flexShrink: 0,
        ...style,
      }}
    >
      <ResourceKindGlyph
        kind={kind}
        size={Math.max(14, Math.round(size * 0.62))}
      />
    </span>
  );
};
