-- Translations run 15-30% longer than their originals, which stay limited to
-- 1,000 characters. Ready title/summary results may hold up to 1,300.
ALTER TABLE translation_results DROP CONSTRAINT translation_results_body_check;
ALTER TABLE translation_results ADD CONSTRAINT translation_results_body_check CHECK (
 (outcome='ready' AND reason='translation_completed' AND translation_kind IS NOT NULL AND
   ((title IS NOT NULL AND summary IS NOT NULL AND abstract IS NULL
      AND length(btrim(title)) BETWEEN 1 AND 500 AND length(summary)<=1300)
    OR (title IS NULL AND summary IS NULL AND abstract IS NOT NULL
      AND length(btrim(abstract)) BETWEEN 1 AND 32000 AND octet_length(abstract)<=32768)))
 OR (outcome<>'ready' AND title IS NULL AND summary IS NULL AND abstract IS NULL AND translation_kind IS NULL)
);
