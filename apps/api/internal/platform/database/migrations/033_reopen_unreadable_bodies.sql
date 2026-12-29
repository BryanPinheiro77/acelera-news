-- Story pages that redirect within their publisher (Google DeepMind to
-- blog.google) or arrive gzip-compressed became readable after these tries
-- (ADR 0058). Relabeled tries no longer count toward a language's three, so
-- those stories are read again. An unreadable page costs no model call.
UPDATE article_body_attempts SET reason = 'unreadable_before_redirects' WHERE reason = 'no_readable_material';
