package trustedevidence

import "github.com/BryanPinheiro77/acelera-news/apps/api/internal/verification"

const (
	primary   = verification.TierPrimary
	authority = verification.TierSecurityAuthority
	research  = verification.TierResearch
	outlet    = verification.TierTrustedOutlet
)

// entries is the initial reviewed list. Add entries through reviewed changes
// only; a page outside this list never counts as support. Primary entries are
// limited to paths the subject alone publishes (blogs, newsrooms, release
// notes, documentation), never forums, trackers, package indexes or community
// posts, because one primary document can be enough to publish a claim.
var entries = []Entry{
	// Security authorities.
	{Host: "cisa.gov", Tier: authority, Paths: []string{"/news-events/", "/known-exploited-vulnerabilities"}},
	{Host: "nvd.nist.gov", Tier: authority, Paths: []string{"/vuln/detail/"}},
	{Host: "cert.br", Tier: authority, Paths: []string{"/docs/", "/alertas/"}},
	{Host: "github.com", Tier: authority, Paths: []string{"/advisories/GHSA-"}},

	// Research archives and venues. Supports what a study reports, not its truth.
	{Host: "arxiv.org", Tier: research, Paths: []string{"/abs/", "/html/", "/pdf/"}},
	{Host: "dl.acm.org", Tier: research, Paths: []string{"/doi/"}},
	{Host: "ieeexplore.ieee.org", Tier: research, Paths: []string{"/document/"}},
	{Host: "aclanthology.org", Tier: research},
	{Host: "usenix.org", Tier: research, Paths: []string{"/conference/", "/system/files/"}},
	{Host: "proceedings.neurips.cc", Tier: research, Paths: []string{"/paper_files/", "/paper/"}},
	{Host: "proceedings.mlr.press", Tier: research},
	{Host: "nature.com", Tier: research, Paths: []string{"/articles/"}},
	{Host: "science.org", Tier: research, Paths: []string{"/doi/"}},

	// Established technology and news outlets, without sponsored or wire
	// press-release sections.
	{Host: "infoq.com", Tier: outlet, Paths: []string{"/news/", "/articles/"}},
	{Host: "arstechnica.com", Tier: outlet},
	{Host: "theverge.com", Tier: outlet},
	{Host: "techcrunch.com", Tier: outlet, Exclude: []string{"/sponsor/"}},
	{Host: "wired.com", Tier: outlet, Paths: []string{"/story/"}},
	{Host: "theregister.com", Tier: outlet},
	{Host: "zdnet.com", Tier: outlet, Paths: []string{"/article/"}},
	{Host: "venturebeat.com", Tier: outlet, Exclude: []string{"/business/", "/press-release/"}},
	{Host: "technologyreview.com", Tier: outlet},
	{Host: "spectrum.ieee.org", Tier: outlet},
	{Host: "lwn.net", Tier: outlet, Paths: []string{"/Articles/"}},
	{Host: "thenewstack.io", Tier: outlet, Exclude: []string{"/sponsored/"}},
	{Host: "bleepingcomputer.com", Tier: outlet, Paths: []string{"/news/"}},
	{Host: "securityweek.com", Tier: outlet},
	{Host: "therecord.media", Tier: outlet},
	{Host: "reuters.com", Tier: outlet, Paths: []string{"/technology/", "/business/", "/world/", "/legal/"}},
	{Host: "apnews.com", Tier: outlet, Paths: []string{"/article/"}},
	{Host: "bloomberg.com", Tier: outlet, Paths: []string{"/news/articles/"}},
	{Host: "tecnoblog.net", Tier: outlet, Paths: []string{"/noticias/"}},
	{Host: "canaltech.com.br", Tier: outlet, Exclude: []string{"/patrocinado/"}},
	{Host: "olhardigital.com.br", Tier: outlet, Exclude: []string{"/patrocinado/"}},

	// Primary sources: subject-controlled publishing paths only.
	{Host: "go.dev", Tier: primary, Subject: "Go", Aliases: []string{"Golang"}, Paths: []string{"/blog/", "/doc/"}},
	{Host: "postgresql.org", Tier: primary, Subject: "PostgreSQL", Aliases: []string{"Postgres"}, Paths: []string{"/docs/", "/support/security/"}},
	{Host: "kubernetes.io", Tier: primary, Subject: "Kubernetes", Aliases: []string{"K8s"}, Paths: []string{"/blog/", "/docs/", "/releases/"}},
	{Host: "github.com", Tier: primary, Subject: "Kubernetes", Aliases: []string{"K8s"},
		Paths: []string{"/kubernetes/kubernetes/releases/", "/kubernetes/kubernetes/blob/master/CHANGELOG/"}},
	{Host: "python.org", Tier: primary, Subject: "Python", Paths: []string{"/downloads/release/"}},
	{Host: "docs.python.org", Tier: primary, Subject: "Python", Paths: []string{"/3/whatsnew/"}},
	{Host: "blog.python.org", Tier: primary, Subject: "Python"},
	{Host: "blog.rust-lang.org", Tier: primary, Subject: "Rust"},
	{Host: "nodejs.org", Tier: primary, Subject: "Node.js", Aliases: []string{"Node"}, Paths: []string{"/en/blog/"}},
	{Host: "devblogs.microsoft.com", Tier: primary, Subject: "TypeScript", Paths: []string{"/typescript/"}},
	{Host: "devblogs.microsoft.com", Tier: primary, Subject: "Microsoft", Exclude: []string{"/typescript/"}},
	{Host: "react.dev", Tier: primary, Subject: "React", Paths: []string{"/blog/"}},
	{Host: "nextjs.org", Tier: primary, Subject: "Next.js", Paths: []string{"/blog/"}},
	{Host: "blog.jetbrains.com", Tier: primary, Subject: "Kotlin", Paths: []string{"/kotlin/"}},
	{Host: "blog.jetbrains.com", Tier: primary, Subject: "JetBrains", Exclude: []string{"/kotlin/"}},
	{Host: "swift.org", Tier: primary, Subject: "Swift", Paths: []string{"/blog/"}},
	{Host: "openjdk.org", Tier: primary, Subject: "OpenJDK", Paths: []string{"/projects/jdk/"}},
	{Host: "kernel.org", Tier: primary, Subject: "Linux", Aliases: []string{"Linux kernel"}, Paths: []string{"/category/releases.html"}},
	{Host: "news.apache.org", Tier: primary, Subject: "Apache Software Foundation", Aliases: []string{"ASF"}},
	{Host: "cncf.io", Tier: primary, Subject: "CNCF", Aliases: []string{"Cloud Native Computing Foundation"}, Paths: []string{"/announcements/"}},
	{Host: "linuxfoundation.org", Tier: primary, Subject: "Linux Foundation", Paths: []string{"/press/"}},
	{Host: "blog.mozilla.org", Tier: primary, Subject: "Mozilla"},
	{Host: "openai.com", Tier: primary, Subject: "OpenAI", Aliases: []string{"ChatGPT"}, Paths: []string{"/index/", "/news/"}},
	{Host: "anthropic.com", Tier: primary, Subject: "Anthropic", Paths: []string{"/news/", "/research/", "/engineering/"}},
	{Host: "deepmind.google", Tier: primary, Subject: "Google DeepMind", Aliases: []string{"DeepMind"}, Paths: []string{"/discover/blog/"}},
	{Host: "blog.google", Tier: primary, Subject: "Google"},
	{Host: "developers.googleblog.com", Tier: primary, Subject: "Google"},
	{Host: "cloud.google.com", Tier: primary, Subject: "Google Cloud", Paths: []string{"/blog/"}},
	{Host: "blogs.microsoft.com", Tier: primary, Subject: "Microsoft"},
	{Host: "news.microsoft.com", Tier: primary, Subject: "Microsoft"},
	{Host: "azure.microsoft.com", Tier: primary, Subject: "Microsoft Azure", Aliases: []string{"Azure"}, Paths: []string{"/en-us/blog/"}},
	{Host: "github.blog", Tier: primary, Subject: "GitHub", Aliases: []string{"GitHub Copilot"}},
	{Host: "apple.com", Tier: primary, Subject: "Apple", Paths: []string{"/newsroom/"}},
	{Host: "developer.apple.com", Tier: primary, Subject: "Apple", Paths: []string{"/news/"}},
	{Host: "about.fb.com", Tier: primary, Subject: "Meta", Paths: []string{"/news/"}},
	{Host: "ai.meta.com", Tier: primary, Subject: "Meta", Aliases: []string{"Llama"}, Paths: []string{"/blog/"}},
	{Host: "engineering.fb.com", Tier: primary, Subject: "Meta"},
	{Host: "aws.amazon.com", Tier: primary, Subject: "AWS", Aliases: []string{"Amazon Web Services"}, Paths: []string{"/blogs/aws/", "/about-aws/whats-new/"}},
	{Host: "nvidianews.nvidia.com", Tier: primary, Subject: "NVIDIA", Aliases: []string{"Nvidia"}, Paths: []string{"/news/"}},
	{Host: "blogs.nvidia.com", Tier: primary, Subject: "NVIDIA", Aliases: []string{"Nvidia"}},
	{Host: "newsroom.intel.com", Tier: primary, Subject: "Intel"},
	{Host: "amd.com", Tier: primary, Subject: "AMD", Paths: []string{"/en/newsroom/"}},
	{Host: "api-docs.deepseek.com", Tier: primary, Subject: "DeepSeek", Paths: []string{"/news/"}},
	{Host: "mistral.ai", Tier: primary, Subject: "Mistral AI", Aliases: []string{"Mistral"}, Paths: []string{"/news/"}},
	{Host: "blog.cloudflare.com", Tier: primary, Subject: "Cloudflare"},
	{Host: "docker.com", Tier: primary, Subject: "Docker", Paths: []string{"/blog/", "/press-release/"}},
	{Host: "hashicorp.com", Tier: primary, Subject: "HashiCorp", Paths: []string{"/blog/"}},
	{Host: "redhat.com", Tier: primary, Subject: "Red Hat", Paths: []string{"/en/blog/", "/en/about/press-releases/"}},
	{Host: "ubuntu.com", Tier: primary, Subject: "Canonical", Aliases: []string{"Ubuntu"}, Paths: []string{"/blog/"}},
	{Host: "canonical.com", Tier: primary, Subject: "Canonical", Paths: []string{"/blog/"}},
	{Host: "blogs.oracle.com", Tier: primary, Subject: "Oracle"},
	{Host: "oracle.com", Tier: primary, Subject: "Oracle", Paths: []string{"/news/"}},
	{Host: "vercel.com", Tier: primary, Subject: "Vercel", Paths: []string{"/blog/", "/changelog/"}},
}
