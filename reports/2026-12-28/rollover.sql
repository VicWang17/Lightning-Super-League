-- Run on the isolated, paused safe23 copy with scripts/sandbox sql.
-- Match each club before computing totals. Missing rows are checked by verify_world.
SELECT s.season_number AS prior_season, COUNT(*) AS paired_clubs,
       SUM(a.current_balance <> b.opening_balance) AS differences,
       SUM(a.current_balance) AS closing, SUM(b.opening_balance) AS opening
  FROM seasons s
  JOIN team_season_finances a ON a.season_id = s.id AND a.deleted_at IS NULL
  JOIN seasons t ON t.season_number = s.season_number+1 AND t.zone_id = s.zone_id
  JOIN team_season_finances b ON b.season_id = t.id AND b.team_id = a.team_id AND b.deleted_at IS NULL
 GROUP BY s.season_number ORDER BY s.season_number;

-- created_at is wall-clock posting time. This is evidence of posting order
-- relative to the first broadcasting income, not the in-game auction time.
SELECT s.season_number AS season, COUNT(*) AS transfer_rows,
       COUNT(DISTINCT f.team_id) AS clubs,
       SUM(IF(f.direction='INCOME',f.amount,0)) AS income,
       SUM(IF(f.direction='EXPENSE',f.amount,0)) AS expense
  FROM finance_transactions f JOIN seasons s ON s.id = f.season_id
  JOIN (SELECT season_id, MIN(created_at) AS opened
          FROM finance_transactions
         WHERE source_type='BROADCAST' AND deleted_at IS NULL GROUP BY season_id) d
    ON f.season_id=d.season_id
 WHERE f.source_type='TRANSFER' AND f.deleted_at IS NULL AND f.created_at<d.opened
 GROUP BY s.season_number ORDER BY s.season_number;
