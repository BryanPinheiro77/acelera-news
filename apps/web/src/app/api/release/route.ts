// The release this server runs (ADR 0046). An open tab compares it with the
// release it was built with to decide whether a safe reload is due.
export const dynamic = "force-dynamic";

export function GET() {
  return Response.json({ release: process.env.ACELERA_RELEASE ?? "" }, { headers: { "Cache-Control": "no-store" } });
}
