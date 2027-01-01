export const dynamic = "force-dynamic";

const USER_AGENT =
  "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36";

function proxied(uri: string, baseUrl: string): string {
  try {
    const absolute = new URL(uri, baseUrl).toString();
    return `/api/doomsday/stream?u=${encodeURIComponent(absolute)}`;
  } catch {
    return uri;
  }
}

function rewritePlaylist(text: string, baseUrl: string): string {
  return text
    .split(/\r?\n/)
    .map((line) => {
      const trimmed = line.trim();
      if (!trimmed) return line;
      if (trimmed.startsWith("#")) {
        return line.replace(/URI="([^"]+)"/g, (_match, uri: string) => `URI="${proxied(uri, baseUrl)}"`);
      }
      return proxied(trimmed, baseUrl);
    })
    .join("\n");
}

async function proxy(request: Request): Promise<Response> {
  const requestUrl = new URL(request.url);
  const raw = requestUrl.searchParams.get("u") ?? "";
  let upstreamUrl: URL;
  try {
    upstreamUrl = new URL(raw);
  } catch {
    return new Response("Bad upstream URL", { status: 400 });
  }
  if (upstreamUrl.protocol !== "http:" && upstreamUrl.protocol !== "https:") {
    return new Response("Unsupported upstream URL", { status: 400 });
  }

  const headers = new Headers({
    "User-Agent": USER_AGENT,
    Accept: "*/*",
  });
  const range = request.headers.get("range");
  if (range) headers.set("Range", range);

  let upstream: Response;
  try {
    upstream = await fetch(upstreamUrl.toString(), {
      method: request.method === "HEAD" ? "HEAD" : "GET",
      headers,
      redirect: "follow",
      cache: "no-store",
    });
  } catch (error) {
    return new Response(
      `Upstream fetch failed: ${error instanceof Error ? error.message : "unknown error"}`,
      { status: 502 },
    );
  }

  const contentType = upstream.headers.get("content-type") ?? "";
  const isPlaylist =
    contentType.toLowerCase().includes("mpegurl") || upstreamUrl.pathname.toLowerCase().endsWith(".m3u8");

  if (isPlaylist) {
    if (!upstream.ok) {
      return new Response(await upstream.text(), { status: upstream.status });
    }
    const text = await upstream.text();
    const rewritten = rewritePlaylist(text, upstream.url || upstreamUrl.toString());
    return new Response(rewritten, {
      status: 200,
      headers: {
        "Content-Type": "application/vnd.apple.mpegurl; charset=utf-8",
        "Cache-Control": "no-store",
      },
    });
  }

  const responseHeaders = new Headers();
  for (const name of [
    "content-type",
    "content-length",
    "content-range",
    "accept-ranges",
    "cache-control",
    "etag",
    "last-modified",
  ]) {
    const value = upstream.headers.get(name);
    if (value) responseHeaders.set(name, value);
  }
  if (!responseHeaders.has("content-type")) {
    responseHeaders.set("content-type", "application/octet-stream");
  }
  responseHeaders.set("Cache-Control", "public, max-age=3600");

  return new Response(request.method === "HEAD" ? null : upstream.body, {
    status: upstream.status,
    statusText: upstream.statusText,
    headers: responseHeaders,
  });
}

export async function GET(request: Request) {
  return proxy(request);
}

export async function HEAD(request: Request) {
  return proxy(request);
}
