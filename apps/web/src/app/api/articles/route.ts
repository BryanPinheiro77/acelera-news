import { forwardArticles } from "@/lib/article-upstream";

export async function GET(request: Request) {
  return forwardArticles(request, process.env.API_ORIGIN ?? "http://127.0.0.1:8080");
}
