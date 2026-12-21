package resident

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Compare a cached grant with live group and account checks. These synthetic
// tables are a test model only. They are neither an issuer nor an app schema.
func TestHouseholdMembershipRehearsal(t *testing.T) {
	bin := os.Getenv("OIKELA_TEST_POSTGRES")
	if bin == "" {
		t.Skip("set OIKELA_TEST_POSTGRES to the PostgreSQL bin directory")
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	query, stop := recoveryPostgres(t, ctx, bin, filepath.Join(t.TempDir(), "db"))
	defer stop()
	check := func(statement, want string) {
		t.Helper()
		got := query("psql", "-XqAt", "-v", "ON_ERROR_STOP=1", "-c", statement)
		if strings.TrimSpace(string(got)) != want {
			t.Fatalf("%s returned %q, want %q", statement, got, want)
		}
	}
	check(`
		CREATE TABLE person (
			home text, who text, admin boolean NOT NULL,
			active boolean NOT NULL DEFAULT true, generation integer NOT NULL DEFAULT 1,
			PRIMARY KEY(home,who)
		);
		CREATE TABLE album_group (home text, who text, album text, PRIMARY KEY(home,who,album),
			FOREIGN KEY(home,who) REFERENCES person);
		CREATE TABLE audit (home text, actor text, removed text, generation integer);
		INSERT INTO person(home,who,admin) VALUES
			('one','first',true),('one','second',true),('one','family',false),
			('one','neighbor',false),('two','family',true);
		INSERT INTO album_group VALUES ('one','family','shared'),('two','family','private');

		-- The caller supplies a verified principal. Model a scoped item grant
		-- carried by either a session or a share. Neither conveys admin rights.
		CREATE FUNCTION can_read(site text, principal text, issued integer, target text, item text)
		RETURNS boolean LANGUAGE sql AS $$
			SELECT EXISTS (
				SELECT FROM person p JOIN album_group g USING(home,who)
				WHERE p.home=site AND p.home=target AND p.who=principal
				  AND p.active AND p.generation=issued AND g.album=item)
		$$;
		CREATE FUNCTION remove_person(site text, principal text, issued integer, victim text)
		RETURNS boolean LANGUAGE plpgsql AS $$
		BEGIN
			-- Serialize changes to this household before counting administrators.
			PERFORM FROM person WHERE home=site ORDER BY who FOR UPDATE;
			IF NOT EXISTS (SELECT FROM person WHERE home=site AND who=principal
				AND active AND admin AND generation=issued) THEN RETURN false; END IF;
			IF NOT EXISTS (SELECT FROM person WHERE home=site AND who<>victim
				AND active AND admin) THEN RETURN false; END IF;
			WITH changed AS (
				UPDATE person SET active=false, generation=generation+1
				WHERE home=site AND who=victim AND active RETURNING home,who,generation
			)
			INSERT INTO audit SELECT home,principal,who,generation FROM changed;
			IF NOT FOUND THEN RETURN false; END IF;
			DELETE FROM album_group WHERE home=site AND who=victim;
			RETURN true;
		END
		$$;`, "")
	const read = "SELECT can_read('one','family',1,'one','shared')"
	check(read, "t")
	check("CREATE TABLE cached AS "+read+" AS allowed", "")
	check("SELECT can_read('one','neighbor',1,'one','shared')", "f")
	check("SELECT can_read('one','family',1,'one','private')", "f")
	check("SELECT can_read('two','family',1,'one','shared')", "f")
	check("SELECT remove_person('one','family',1,'second')", "f")
	check("SELECT remove_person('one','first',1,'second')", "t")
	check("SELECT remove_person('one','second',1,'family')", "f")
	check("SELECT remove_person('one','first',1,'first')", "f")
	check("SELECT remove_person('two','family',1,'family')", "f")
	check("SELECT count(*) FROM audit", "1")

	// A lost connection before commit must leave both permission and audit
	// unchanged. After commit, retry cannot duplicate the event.
	const remove = "SELECT remove_person('one','first',1,'family')"
	check("BEGIN; "+remove, "t") // psql disconnects before COMMIT
	check(read, "t")
	check("SELECT count(*) FROM audit", "1")
	check(remove, "t")
	check(remove, "f")
	check("SELECT allowed FROM cached", "t")
	check(read, "f")
	check("SELECT active FROM person WHERE home='one' AND who='family'", "f")
	check("SELECT can_read('two','family',1,'two','private')", "t")
	check("SELECT * FROM audit ORDER BY removed", "one|first|family|2\none|first|second|2")

	// A cached allow would still say yes. Even after explicit readmission,
	// neither old group membership nor a previous grant should come back.
	check("UPDATE person SET active=true WHERE home='one' AND who='family'", "")
	const fresh = "SELECT can_read('one','family',2,'one','shared')"
	check(fresh, "f")
	check("INSERT INTO album_group VALUES ('one','family','shared')", "")
	check(read, "f")
	check(fresh, "t")
}
