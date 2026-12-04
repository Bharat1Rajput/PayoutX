DROP TRIGGER IF EXISTS trg_postings_balanced ON postings;
DROP FUNCTION IF EXISTS check_journal_balanced();
DROP TABLE IF EXISTS postings;
DROP TABLE IF EXISTS journals;
DROP TABLE IF EXISTS accounts;
