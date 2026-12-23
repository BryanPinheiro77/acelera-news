import type { MetadataRoute } from "next";
import { indexable } from "@/lib/indexing";

export const dynamic = "force-dynamic";

export default function robots(): MetadataRoute.Robots {
  return indexable(process.env.SITE_URL)
    ? { rules: { userAgent: "*", allow: "/", disallow: ["/api/", "/feed/preview", "/admin"] } }
    : { rules: { userAgent: "*", disallow: "/" } };
}
