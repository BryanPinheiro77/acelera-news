import { forwardArticles } from "@/lib/article-upstream";
import { getI18n } from "@/lib/i18n/server";

export async function GET(request: Request) {
  const { locale } = await getI18n();
  return forwardArticles(request, process.env.API_ORIGIN ?? "http://127.0.0.1:8080", locale);
}
