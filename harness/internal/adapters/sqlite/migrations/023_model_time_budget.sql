ALTER TABLE budgets ADD COLUMN model_time_limit INTEGER NOT NULL DEFAULT 0 CHECK(model_time_limit>=0);
ALTER TABLE budgets ADD COLUMN model_time_spent INTEGER NOT NULL DEFAULT 0 CHECK(model_time_spent>=0);
ALTER TABLE budgets ADD COLUMN model_time_reserved INTEGER NOT NULL DEFAULT 0 CHECK(model_time_reserved>=0);
ALTER TABLE budgets ADD COLUMN model_time_gate_reserve INTEGER NOT NULL DEFAULT 0 CHECK(model_time_gate_reserve>=0);
ALTER TABLE attempts ADD COLUMN model_time_reservation INTEGER NOT NULL DEFAULT 0 CHECK(model_time_reservation>=0);
