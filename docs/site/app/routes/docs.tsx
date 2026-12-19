import '../docs.css';
import type { Route } from './+types/docs';
import { use, useEffect } from 'react';
import { DocsLayout } from 'fumadocs-ui/layouts/notebook';
import { DocsBody, DocsDescription, DocsPage, DocsTitle } from 'fumadocs-ui/layouts/notebook/page';
import { getBreadcrumbItems } from 'fumadocs-core/breadcrumb';
import { useFumadocsLoader } from 'fumadocs-core/source/client';
import { docs, source } from '@/lib/source';
import { baseOptions } from '@/lib/layout.shared';
import { DocsHeader } from '@/components/docs-header';
import { SiteFooter } from '@/components/site-footer';
import { useMDXComponents } from '@/components/mdx';
import { seo } from '@/lib/seo';
import monoAscii from '../assets/jetbrains-mono-ascii.woff2?url';
import { preloadAllDocsPages } from '@/lib/docs-preload';

export const links: Route.LinksFunction = () => [{ rel: 'preload', href: monoAscii, as: 'font', type: 'font/woff2', crossOrigin: 'anonymous' }];

let serializedTree: ReturnType<typeof source.serializePageTree> | undefined;

async function pageData(params: { '*'?: string }) {
  const slugs = (params['*'] ?? '').split('/').filter((v) => v.length > 0);
  const page = source.getPage(slugs);
  if (!page) throw new Response('Not found', { status: 404 });
  const crumbs = getBreadcrumbItems(page.url, source.getPageTree(), { includePage: true, includeRoot: true })
    .filter((c) => typeof c.name === 'string' && c.url)
    .map((c) => ({ name: c.name as string, path: c.url! }));
  return { path: page.path, url: page.url, title: page.data.title, description: page.data.description ?? '', updated: page.data.updated, crumbs, pageTree: await (serializedTree ??= source.serializePageTree(source.getPageTree())) };
}

export function loader({ params }: Route.LoaderArgs) {
  return pageData(params);
}

export async function clientLoader({ params }: Route.ClientLoaderArgs) {
  const [data] = await Promise.all([pageData(params), preloadPage(params)]);
  return data;
}

function preloadPage(params: { '*'?: string }) {
  const page = source.getPage((params['*'] ?? '').split('/').filter((v) => v.length > 0));
  return page ? docs.getPage(page.path)!.preload() : Promise.resolve();
}

export function meta({ loaderData: data }: Route.MetaArgs) {
  if (!data) return [{ title: 'Mitoshi' }];
  return seo({ path: data.url, title: `Mitoshi docs · ${data.title}`, description: data.description, crumbs: data.crumbs, doc: { updated: data.updated } });
}

function Content({ path }: { path: string }) {
  const page = docs.getPage(path);
  if (!page) throw new Error(`unknown page: ${path}`);
  const { toc } = use(page.load());
  const Mdx = page.body;
  return (
    <DocsPage toc={toc} full={page.full}>
      <DocsTitle id="main">{page.title}</DocsTitle>
      <DocsDescription>{page.description}</DocsDescription>
      <DocsBody>
        <Mdx components={useMDXComponents()} />
      </DocsBody>
    </DocsPage>
  );
}

export default function Page({ loaderData }: Route.ComponentProps) {
  const { pageTree } = useFumadocsLoader(loaderData);
  const base = baseOptions();
  useEffect(() => preloadAllDocsPages(), []);
  return (
    <>
      <DocsLayout {...base} nav={{ ...base.nav, mode: 'top' }} slots={{ header: DocsHeader }} tabs={false} tree={pageTree}>
        <Content path={loaderData.path} />
      </DocsLayout>
      <SiteFooter />
    </>
  );
}
