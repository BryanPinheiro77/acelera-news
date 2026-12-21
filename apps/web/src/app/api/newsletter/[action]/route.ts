import { forwardNewsletter } from "@/lib/newsletter-upstream";

async function forward(request: Request, context: { params: Promise<{ action: string }> }) {
  const { action } = await context.params;
  return forwardNewsletter(request, action, process.env.API_ORIGIN ?? "http://127.0.0.1:8080", process.env.SITE_URL ?? new URL(request.url).origin);
}

export const GET = forward;
export const POST = forward;
