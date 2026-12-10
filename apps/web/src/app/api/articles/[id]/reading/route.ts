import { getI18n } from "@/lib/i18n/server";
import { forwardReading } from "@/lib/article-upstream";

export async function GET(request: Request, { params }: { params: Promise<{ id: string }> }) {
  const [{ id }, { locale }] = await Promise.all([params, getI18n()]);
  return forwardReading(request, process.env.API_ORIGIN ?? "http://127.0.0.1:8080", id, locale);
}
