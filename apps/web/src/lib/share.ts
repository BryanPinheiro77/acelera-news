/**
 * Share links built from the canonical article URL (issue #213). They are
 * plain links to each network's own share page: no third-party scripts, and
 * nothing is sent until the reader clicks.
 */
export function shareLinks(url: string, title: string): { name: string; href: string }[] {
  return [
    { name: "WhatsApp", href: `https://wa.me/?text=${encodeURIComponent(`${title} ${url}`)}` },
    { name: "LinkedIn", href: `https://www.linkedin.com/sharing/share-offsite/?url=${encodeURIComponent(url)}` },
    { name: "X", href: `https://x.com/intent/post?text=${encodeURIComponent(title)}&url=${encodeURIComponent(url)}` },
  ];
}
