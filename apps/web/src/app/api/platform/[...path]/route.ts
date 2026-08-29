import { NextRequest, NextResponse } from "next/server";
export const dynamic = "force-dynamic";
async function proxy(
  request: NextRequest,
  { params }: { params: Promise<{ path: string[] }> },
) {
  const base = process.env.PLATFORM_API_URL;
  if (!base)
    return NextResponse.json(
      {
        code: "dependency_unavailable",
        message: "The Platform API is not configured.",
      },
      { status: 503 },
    );
  const { path } = await params;
  const url = new URL(`/api/v1/${path.join("/")}`, base);
  url.search = request.nextUrl.search;
  const headers = new Headers({ Accept: "application/json" });
  const contentType = request.headers.get("content-type");
  if (contentType) headers.set("Content-Type", contentType);
  const key = request.headers.get("idempotency-key");
  if (key) headers.set("Idempotency-Key", key);
  if (process.env.PLATFORM_API_DEVELOPMENT_ROLE)
    headers.set(
      "X-Development-Role",
      process.env.PLATFORM_API_DEVELOPMENT_ROLE,
    );
  if (process.env.PLATFORM_API_DEVELOPMENT_PRINCIPAL)
    headers.set(
      "X-Development-Principal",
      process.env.PLATFORM_API_DEVELOPMENT_PRINCIPAL,
    );
  if (process.env.PLATFORM_API_DEVELOPMENT_TEAMS)
    headers.set(
      "X-Development-Teams",
      process.env.PLATFORM_API_DEVELOPMENT_TEAMS,
    );
  try {
    const response = await fetch(url, {
      method: request.method,
      headers,
      body: ["GET", "HEAD"].includes(request.method)
        ? undefined
        : await request.arrayBuffer(),
      signal: AbortSignal.timeout(10_000),
      cache: "no-store",
    });
    return new NextResponse(response.body, {
      status: response.status,
      headers: {
        "Content-Type":
          response.headers.get("content-type") ?? "application/json",
        "X-Request-ID": response.headers.get("x-request-id") ?? "",
      },
    });
  } catch {
    return NextResponse.json(
      {
        code: "dependency_unavailable",
        message: "The Platform API is unavailable.",
      },
      { status: 503 },
    );
  }
}
export const GET = proxy;
export const POST = proxy;
export const PATCH = proxy;
