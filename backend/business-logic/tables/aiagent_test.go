package tables

import (
	"errors"
	"testing"
	"time"

	fcodeunits "github.com/hansjlachmann/goeasyerp/backend/foundation/codeunits"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/database"
	apperrors "github.com/hansjlachmann/goeasyerp/backend/foundation/errors"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/secrets"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/session"
	ftables "github.com/hansjlachmann/goeasyerp/backend/foundation/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/types"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// aiAgentSetup: the global tables an agent needs, an agent user SALESBOT with a role in
// company c1, a provider and the built-in skills
func aiAgentSetup(t *testing.T) ftables.Source {
	t.Helper()
	db := newTestDB(t)
	src := ftables.DBSource(db, "", database.DBTypeSQLite)
	for _, table := range []interface {
		CreateTableWithDBType(database.Executor, string, database.DBType) error
	}{gtables.NewUser(src), gtables.NewUserMember(src), gtables.NewAIProvider(src), gtables.NewAIAgent(src),
		gtables.NewAISkill(src), gtables.NewAIAgentSkill(src), gtables.NewObject(src), gtables.NewCompany(src)} {
		if err := table.CreateTableWithDBType(db, "", database.DBTypeSQLite); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"c1", "c2"} {
		company := gtables.NewCompany(src)
		company.Init()
		company.Name = types.Text(name)
		if err := company.InsertOrError(false); err != nil {
			t.Fatal(err)
		}
	}
	user := gtables.NewUser(src)
	user.Init()
	user.User_id = "SALESBOT"
	user.User_name = "Sales robot"
	user.Kind = gtables.User_Kind.AIAgent
	user.Active = true
	if err := user.InsertOrError(true); err != nil {
		t.Fatal(err)
	}
	member := gtables.NewUserMember(src)
	member.Init()
	member.User_id = "SALESBOT"
	member.Role_id = "AI-SALES"
	member.Company = "c1"
	if err := member.InsertOrError(true); err != nil {
		t.Fatal(err)
	}
	provider := gtables.NewAIProvider(src)
	provider.Init()
	provider.Code = "ANTHROPIC"
	if err := provider.InsertOrError(true); err != nil {
		t.Fatal(err)
	}
	object := gtables.NewObject(src)
	object.Init()
	object.Type = gtables.Object_Type.Codeunit
	object.Id = 74
	object.Name = "Purch.-Get Receipt"
	object.Runnable = true
	if err := object.InsertOrError(false); err != nil {
		t.Fatal(err)
	}
	object.Id = 81
	object.Name = "Sales-Post (Yes/No)"
	if err := object.InsertOrError(false); err != nil {
		t.Fatal(err)
	}
	if err := EnsureBuiltInAISkills(db, database.DBTypeSQLite); err != nil {
		t.Fatal(err)
	}
	return src
}

func wantAppError(t *testing.T, err error, code apperrors.ErrorCode) {
	t.Helper()
	var appErr *apperrors.AppError
	if !errors.As(err, &appErr) || appErr.Code != code {
		t.Fatalf("got %v, want %s", err, code)
	}
}

// An agent takes the provider's model and that model's prices; it becomes active only with
// everything it needs to run
func TestAIAgentSetup(t *testing.T) {
	defer secrets.SetKeyForTest("test key")()
	src := aiAgentSetup(t)
	agent := gtables.NewAIAgent(src)
	agent.Init()
	if err := agent.Validate("user_id", types.NewCode("SALESBOT")); err != nil {
		t.Fatal(err)
	}
	if agent.Description != "Sales robot" {
		t.Errorf("description %q", agent.Description)
	}
	if err := agent.Validate("provider_code", types.NewCode("ANTHROPIC")); err != nil {
		t.Fatal(err)
	}
	if agent.Model != "claude-opus-5-5" || agent.Output_price.String() != "20" {
		t.Errorf("model %q, output price %s", agent.Model, agent.Output_price.String())
	}
	if !agent.Dry_run || agent.Imap_port != 993 || agent.Max_tool_calls_per_e_mail != 40 {
		t.Errorf("defaults: dry run %v, port %d, tool calls %d", agent.Dry_run, agent.Imap_port, agent.Max_tool_calls_per_e_mail)
	}
	if err := agent.Validate("model", types.Text("claude-sonnet-5-5")); err != nil {
		t.Fatal(err)
	}
	if agent.Input_price.String() != "2" || agent.Cache_read_price.String() != "0.1" {
		t.Errorf("sonnet prices %s / %s", agent.Input_price.String(), agent.Cache_read_price.String())
	}
	wantAppError(t, agent.Validate("company", types.Text("c2")), apperrors.ErrAIAgentNoRole)
	if err := agent.Validate("company", types.Text("c1")); err != nil {
		t.Fatal(err)
	}
	if err := agent.InsertOrError(true); err != nil {
		t.Fatal(err)
	}

	wantAppError(t, agent.Validate("active", true), apperrors.ErrAIAgentActiveNeeds)
	agent.Active = false
	agent.Mailbox_address = "orders@example.com"
	agent.App_password = "app password"
	wantAppError(t, agent.Validate("active", true), apperrors.ErrAIAgentNoSkill)
	agent.Active = false
	agentSkill := gtables.NewAIAgentSkill(src)
	agentSkill.Init()
	agentSkill.Agent_user_id = "SALESBOT"
	agentSkill.Skill_code = "SALES-ORDER"
	if err := agentSkill.InsertOrError(true); err != nil {
		t.Fatal(err)
	}
	if agentSkill.Sequence != 10 {
		t.Errorf("sequence %d", agentSkill.Sequence)
	}
	if err := agent.Validate("active", true); err != nil {
		t.Fatal(err)
	}
	if err := agent.ModifyOrError(true); err != nil {
		t.Fatal(err)
	}

	// the skill an agent has is not deleted; deleting the agent takes its skills along
	skill := gtables.NewAISkill(src)
	if !skill.Get(types.NewCode("SALES-ORDER")) {
		t.Fatal("built-in skill missing")
	}
	wantAppError(t, skill.DeleteOrError(true), apperrors.ErrAISkillBuiltInDelete)
	if err := agent.DeleteOrError(true); err != nil {
		t.Fatal(err)
	}
	agentSkill.Reset()
	if agentSkill.FindFirst() {
		t.Error("the agent's skills stayed")
	}

	// only SUPER users set agents up
	fcodeunits.SetCurrentAccess(&session.Session{UserID: "CLERK", HasRoles: true})
	t.Cleanup(fcodeunits.ClearCurrentContext)
	agent.Init()
	agent.User_id = "SALESBOT"
	wantAppError(t, agent.InsertOrError(true), apperrors.ErrAISuperOnly)
}

// Allowed Senders: addresses or @domain, tidied; anything else refused. The mailbox server is
// not an address the server refuses.
func TestAIAgentSendersAndServer(t *testing.T) {
	senders, err := ParseAllowedSenders(" Orders@Example.com; @customer.example.org ,b@x.no")
	if err != nil {
		t.Fatal(err)
	}
	if len(senders) != 3 || senders[0] != "orders@example.com" || senders[1] != "@customer.example.org" {
		t.Errorf("senders %q", senders)
	}
	for _, bad := range []string{"not an address", "@nodot", "@bad_domain.com", "a@b@c.com"} {
		_, err := ParseAllowedSenders(bad)
		wantAppError(t, err, apperrors.ErrAIAgentSender)
	}
	src := aiAgentSetup(t)
	agent := gtables.NewAIAgent(src)
	agent.Init()
	wantAppError(t, agent.Validate("imap_server", types.Text("169.254.169.254")), apperrors.ErrAIAgentServerNotAllowed)
	if err := agent.Validate("imap_server", types.Text(" imap.example.com ")); err != nil || agent.Imap_server != "imap.example.com" {
		t.Errorf("server %q %v", agent.Imap_server, err)
	}
}

// A skill names known tables and routines; security and system tables, posted entries,
// setups and postings are refused; the built-in skills pass their own checks
func TestAISkillLists(t *testing.T) {
	src := aiAgentSetup(t)
	for _, builtIn := range aiBuiltInSkills {
		skill := gtables.NewAISkill(src)
		if !skill.Get(types.NewCode(builtIn.Code)) || !skill.Built_in || skill.Version != builtIn.Version {
			t.Fatalf("built-in skill %s not written", builtIn.Code)
		}
		if err := checkAISkillLists(skill); err != nil {
			t.Errorf("%s: %v", builtIn.Code, err)
		}
	}
	skill := gtables.NewAISkill(src)
	skill.Init()
	skill.Code = "TEST"
	if err := skill.Validate("read_tables", types.Text("customer;  sales_header\nSales_Line")); err != nil {
		t.Fatal(err)
	}
	if skill.Read_tables != "Customer; Sales_Header; Sales_Line" {
		t.Errorf("read tables %q", skill.Read_tables)
	}
	wantAppError(t, skill.Validate("read_tables", types.Text("Customer; Nonsense")), apperrors.ErrAISkillUnknownTable)
	for _, table := range []string{"User", "Permission", "API_Token", "AI_Agent", "Company", "Job_Queue"} {
		wantAppError(t, skill.Validate("read_tables", types.Text(table)), apperrors.ErrAISkillTableNotAllowed)
	}
	for _, table := range []string{"Customer_ledger_entry", "Sales_Receivables_Setup"} {
		name, ok := aiSkillTableName(table)
		if !ok {
			t.Fatalf("no table %s", table)
		}
		skill.Read_tables = types.Text("Customer; Sales_Header; " + name)
		wantAppError(t, skill.Validate("write_tables", types.Text(name)), apperrors.ErrAISkillTableNotAllowed)
	}
	wantAppError(t, skill.Validate("write_tables", types.Text("Sales_Line")), apperrors.ErrAISkillWriteNotRead)
	if err := skill.Validate("write_tables", types.Text("sales_header")); err != nil || skill.Write_tables != "Sales_Header" {
		t.Errorf("write tables %q %v", skill.Write_tables, err)
	}
	if err := skill.Validate("routines", types.Text("Codeunit:74")); err != nil || skill.Routines != "codeunit:74" {
		t.Errorf("routines %q %v", skill.Routines, err)
	}
	wantAppError(t, skill.Validate("routines", types.Text("codeunit:81")), apperrors.ErrAISkillRoutineNotAllowed)
	wantAppError(t, skill.Validate("routines", types.Text("codeunit:12345")), apperrors.ErrAISkillUnknownRoutine)
	wantAppError(t, skill.Validate("routines", types.Text("print everything")), apperrors.ErrAISkillUnknownRoutine)
	wantAppError(t, skill.Validate("routines", types.Text("table:AI_Provider.TestConnection")), apperrors.ErrAISkillTableNotAllowed)
}

// Reset to Default gives a built-in skill its text back; a skill of one's own has none
func TestAISkillResetToDefault(t *testing.T) {
	src := aiAgentSetup(t)
	skill := gtables.NewAISkill(src)
	if !skill.Get(types.NewCode("PURCH-INVOICE")) {
		t.Fatal("built-in skill missing")
	}
	skill.Instructions = "my own text"
	if err := skill.ModifyOrError(true); err != nil {
		t.Fatal(err)
	}
	d := fcodeunits.OpenDialogWithID("", "ai-skill-reset-test")
	fcodeunits.SetCurrentDialog(d)
	t.Cleanup(fcodeunits.ClearCurrentDialog)
	go func() {
		for ev := range d.Events() {
			if ev.EventType == "confirm" {
				for !d.RespondToConfirm(ev.ConfirmID, true) {
					time.Sleep(time.Millisecond)
				}
			}
		}
	}()
	if _, err := AISkillResetToDefault(skill); err != nil {
		t.Fatal(err)
	}
	builtIn, _ := builtInAISkill("PURCH-INVOICE")
	if skill.Instructions.String() != builtIn.Instructions || skill.Routines != "codeunit:74" {
		t.Errorf("not reset: %q", skill.Routines)
	}
	own := gtables.NewAISkill(src)
	own.Init()
	own.Code = "OWN"
	if err := own.InsertOrError(true); err != nil {
		t.Fatal(err)
	}
	_, err := AISkillResetToDefault(own)
	wantAppError(t, err, apperrors.ErrAISkillNotBuiltIn)
}

// An AI agent's user has no password, is never SUPER, and stays an agent while its AI Agent
// record exists; API Only and Kind follow each other
func TestUserKind(t *testing.T) {
	src := aiAgentSetup(t)
	user := gtables.NewUser(src)
	if !user.Get(types.NewCode("SALESBOT")) {
		t.Fatal("user")
	}
	wantAppError(t, SetPassword(user, "a long password 123"), apperrors.ErrAIAgentNoPassword)
	member := gtables.NewUserMember(src)
	member.Init()
	member.User_id = "SALESBOT"
	member.Role_id = "SUPER"
	member.Company = ""
	wantAppError(t, member.InsertOrError(true), apperrors.ErrAIAgentSuper)

	agent := gtables.NewAIAgent(src)
	agent.Init()
	agent.User_id = "SALESBOT"
	if err := agent.InsertOrError(true); err != nil {
		t.Fatal(err)
	}
	wantAppError(t, user.Validate("kind", gtables.User_Kind.Person), apperrors.ErrAIAgentKindChange)

	// a person who is SUPER does not become an agent; becoming one removes the password
	person := gtables.NewUser(src)
	person.Init()
	person.User_id = "ANNA"
	if err := SetPassword(person, "a long password 123"); err != nil {
		t.Fatal(err)
	}
	if err := person.InsertOrError(true); err != nil {
		t.Fatal(err)
	}
	if err := person.Validate("kind", gtables.User_Kind.AIAgent); err != nil || person.Password_hash != "" {
		t.Errorf("password %q %v", person.Password_hash, err)
	}
	person.Kind = gtables.User_Kind.Person
	member.User_id = "ANNA"
	if err := member.InsertOrError(true); err != nil {
		t.Fatal(err)
	}
	wantAppError(t, person.Validate("kind", gtables.User_Kind.AIAgent), apperrors.ErrAIAgentSuper)

	// API Only and Kind
	person.Kind = gtables.User_Kind.Person
	if err := person.Validate("api_only", true); err != nil || person.Kind != gtables.User_Kind.APIOnly {
		t.Errorf("kind %v %v", person.Kind, err)
	}
	if err := person.Validate("kind", gtables.User_Kind.Person); err != nil || person.Api_only {
		t.Errorf("api only %v %v", person.Api_only, err)
	}
	person.Api_only = true // a program that knows only API Only
	if err := person.ModifyOrError(true); err != nil {
		t.Fatal(err)
	}
	if person.Kind != gtables.User_Kind.APIOnly {
		t.Errorf("kind after modify %v", person.Kind)
	}
}
