-- The body copy guard loosens from 12 to 25 consecutive words (ADR 0058).
-- Rejections under the 12-word guard are relabeled so they no longer count
-- toward a language's three tries; those stories get a fresh chance.
UPDATE article_body_attempts SET reason = 'copied_text_strict' WHERE reason = 'copied_text';
