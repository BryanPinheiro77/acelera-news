import { DiscoveryFeed } from "./discovery-feed";
import { SiteFooter } from "./site-footer";
import { routeSelection, type Area, type TopicID, type SearchValues } from "@/lib/discovery";

export function DiscoveryPage({ area, topic, search }: { area: Area; topic?: TopicID; search: SearchValues }) {
  return <div className="site-shell">
    <DiscoveryFeed area={area} value={routeSelection(area,search,topic)} />
    <SiteFooter surface="feed" />
  </div>;
}
