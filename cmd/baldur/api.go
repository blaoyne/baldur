package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"github.com/blaoyne/baldur/internal/web"
	"github.com/blaoyne/baldur/ui/i18n"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/blaoyne/baldur/internal/config"
	"github.com/blaoyne/baldur/internal/core"
	"github.com/blaoyne/baldur/internal/notify"
	"github.com/blaoyne/baldur/internal/pveapi"
	"github.com/blaoyne/baldur/internal/selfupd"
	"github.com/blaoyne/baldur/internal/sshx"
	"github.com/blaoyne/baldur/ui"
)

// installKey – w trybie -demo podmieniany (pokaz nie łączy się z niczym)
var installKey = sshx.InstallKey

// dispatch – wywołania z okna: nazwa metody i argumenty w JSON.
// dispatchView – polecenia konta tylko do podglądu; lista jest w core.App.View (i tu słownik języka)
func dispatchView(a *core.App, method string, raw []byte) (any, error) {
	var arg struct {
		Kind   string `json:"kind"`
		ID     int    `json:"id"`
		Range  string `json:"range"`
		Act    string `json:"act"`
		Target string `json:"target"`
		Data   string `json:"data"`
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &arg); err != nil {
			return nil, errors.New("złe polecenie")
		}
	}
	if method == "i18n" {
		return i18n.Dict(arg.Data), nil
	}
	res, err := a.View(method, arg.Kind, arg.ID, arg.Range, arg.Act, arg.Target)
	if errors.Is(err, core.ErrViewOnly) {
		return nil, web.ErrNotAllowed
	}
	return res, err
}

func dispatch(a *core.App, method string, raw []byte) (any, error) {
	var arg struct {
		Keys     []string            `json:"keys"`
		Ver      []core.VerItem      `json:"ver"`
		Key      string              `json:"key"`
		Confirm  string              `json:"confirm"`
		Password string              `json:"password"`
		Target   string              `json:"target"`
		Name     string              `json:"name"`
		Cfg      config.Config       `json:"cfg"`
		Sel      map[string][]string `json:"sel"`
		Theme    string              `json:"theme"`
		Font     string              `json:"font"`
		Tool     string              `json:"tool"`
		Skip     map[string]string   `json:"skip"`
		Kind     string              `json:"kind"`
		ID       int                 `json:"id"`
		Range    string              `json:"range"`
		Act      string              `json:"act"`
		Snap     string              `json:"snap"`
		Start    bool                `json:"start"`
		UPID     string              `json:"upid"`
		Tail     int                 `json:"tail"`
		TID      string              `json:"tid"`
		Cols     int                 `json:"cols"`
		Rows     int                 `json:"rows"`
		From     int64               `json:"from"`
		Data     string              `json:"data"`
		Path     string              `json:"path"`
		IP       string              `json:"ip"`
		CT       core.NewCT          `json:"ct"`
		Opts     core.CtOpts         `json:"opts"`
		Job      core.BackupJob      `json:"job"`
		Node     core.NodeOpts       `json:"node"`
		Report   core.ReportReq      `json:"report"`
		Win      core.WinCfg         `json:"win"`
		Restore  core.RestoreReq     `json:"restore"`
		Stack    core.StackEdit      `json:"stack"`
		Adopt    string              `json:"adopt"`
		Q        string              `json:"q"`
		Host     string              `json:"host"`
		Sev      int                 `json:"sev"`
		Since    int64               `json:"since"`
		Before   int64               `json:"before"`
		Port     int                 `json:"port"`
		Days     int                 `json:"days"`
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &arg); err != nil {
			return nil, err
		}
	}
	switch method {
	case "winSave":
		return nil, a.WinSave(arg.Win)
	case "winRun":
		return nil, a.WinRun()
	case "getState":
		return a.State(), nil
	case "check":
		return nil, a.Check()
	case "upgrade":
		return nil, a.Upgrade(arg.Keys)
	case "stop":
		a.StopAfterCurrent()
		return nil, nil
	case "refresh":
		go a.Refresh()
		return nil, nil
	case "reboot":
		return nil, a.Reboot(arg.Key, arg.Confirm, arg.Password)
	case "saveConfig":
		err := a.SaveConfig(arg.Cfg)
		if err == nil {
			go a.Refresh()
		}
		return nil, err
	case "report":
		return a.Report(arg.Report), nil
	case "setTimeZone":
		return nil, a.SetTimeZone(arg.Data)
	case "openRepo": // tylko okno na Windows: strona projektu w zwykłej przeglądarce
		if a.Mode == "web" || runtime.GOOS != "windows" || !strings.HasPrefix(arg.Name, "/") && arg.Name != "" {
			return nil, errors.New("nieznane działanie")
		}
		return nil, exec.Command("rundll32", "url.dll,FileProtocolHandler", core.Repo+arg.Name).Start()
	case "setLang":
		return nil, a.SetLang(arg.Data)
	case "i18n":
		return i18n.Dict(arg.Data), nil
	case "testKeys":
		go a.TestKeys()
		return nil, nil
	case "setupKey":
		return nil, a.SetupKey(arg.Target, arg.Password, installKey)
	case "prepareHost":
		return nil, a.PrepareHost(arg.Target, arg.Password)
	case "monitor":
		return a.Monitor(arg.Kind == "wan")
	case "guest":
		return a.Guest(arg.Kind, arg.ID, arg.Range, arg.Act)
	case "backupInfo":
		return a.BackupInfo(arg.Act)
	case "backupSave":
		return nil, a.BackupSave(arg.Job)
	case "backupCreate":
		return nil, a.BackupCreate(arg.Job)
	case "backupDelete":
		return nil, a.BackupDelete(arg.Key)
	case "backupRemove":
		return nil, a.BackupRemove(arg.ID, arg.Key)
	case "backupPurge":
		return a.BackupPurge(arg.ID, arg.Keys)
	case "backupProtect":
		return nil, a.BackupProtect(arg.ID, arg.Key, arg.Start)
	case "restoreInfo":
		return a.RestoreInfo(arg.ID, arg.Key)
	case "setHostName":
		return nil, a.SetHostName(arg.Target, arg.Name)
	case "destroyInfo":
		return a.DestroyInfo(arg.ID)
	case "destroy":
		return nil, a.Destroy(arg.ID, arg.Confirm, arg.Start)
	case "restore":
		return nil, a.Restore(arg.Restore)
	case "netLink":
		return nil, a.NetLink(arg.ID, arg.From)
	case "backupVerify":
		u, err := a.BackupVerify(arg.ID, arg.Key, arg.Kind == "all")
		return map[string]string{"upid": u}, err
	case "backupSeen":
		return nil, a.WatchSeen(arg.Key)
	case "backupNames":
		return a.BackupNames()
	case "backupStop":
		return nil, a.BackupStop(arg.UPID)
	case "backupLive":
		return a.BackupLive(arg.UPID, true)
	case "pbsInfo":
		return a.PbsInfo(true)
	case "pbsSchedule":
		return nil, a.PbsSchedule(arg.Kind, arg.Key, arg.Data)
	case "pbsRun":
		u, err := a.PbsRun(arg.Kind, arg.Key)
		return map[string]string{"upid": u}, err
	case "pbsReload":
		return nil, a.PbsReload()
	case "apps":
		return a.Apps(arg.Target)
	case "dockCtl":
		return a.DockCtl(arg.Target, arg.Name, arg.Act)
	case "stackCtl":
		return a.StackCtl(arg.Target, arg.Name, arg.Act)
	case "stackRead":
		if arg.Adopt != "" {
			return a.AdoptRead(arg.Target, arg.Adopt, arg.Name)
		}
		return a.StackRead(arg.Target, arg.Name)
	case "stackCheck":
		return a.StackCheck(arg.Stack)
	case "stackApply":
		return nil, a.StackApply(arg.Stack)
	case "stackRename":
		return nil, a.StackRename(arg.Stack)
	case "stackRestore":
		return nil, a.StackRestore(arg.Stack)
	case "dockTail":
		return a.DockTail(arg.Target, arg.Name)
	case "progs":
		return a.Progs(arg.Target)
	case "composeInstall":
		return nil, a.ComposeInstall(arg.Target)
	case "progsInstall":
		return nil, a.ProgsInstall(arg.Target, arg.Keys)
	case "hostNet":
		return a.HostNet(arg.Start)
	case "dockUp":
		return nil, a.DockUp(arg.Sel, arg.Start)
	case "putChunk": // okno na Windows nie ma serwera www – kawałki idą tą drogą
		b, err := base64.StdEncoding.DecodeString(arg.Data)
		if err != nil {
			return nil, errors.New("złe polecenie")
		}
		return nil, a.PutChunk(arg.TID, arg.From, b)
	case "smart":
		return a.Smart(arg.Target, arg.Start)
	case "tags":
		return a.Tags()
	case "tagSave":
		return nil, a.TagSave(arg.Key, arg.Name, arg.Data, arg.Act)
	case "tagPut":
		if arg.Kind == "host" {
			return nil, a.HostTag(arg.Target, arg.Name, arg.Start)
		}
		return nil, a.TagPut(arg.Kind, arg.ID, arg.Name, arg.Start)
	case "putStart":
		return a.PutStart(arg.Target, arg.Path, arg.Name, arg.From, arg.Start, arg.Range, arg.Snap)
	case "putEnd":
		return nil, a.PutEnd(arg.TID, arg.Act == "abort")
	case "pbsHist":
		return a.PbsHist(arg.Range)
	case "verifyAll":
		return nil, a.VerifyAll(arg.Ver)
	case "verifyAllGet":
		return a.VerifyAllGet(), nil
	case "verifyAllStop":
		return nil, a.VerifyAllStop()
	case "pbsStop":
		return nil, a.PbsStop(arg.UPID)
	case "pbsTask":
		return a.PbsTask(arg.UPID)
	case "backupRun":
		upid, note, err := a.BackupRun(arg.Key)
		return map[string]string{"upid": upid, "note": note}, err
	case "guestAction":
		upid, err := a.GuestAction(arg.Kind, arg.ID, arg.Act, arg.Snap, arg.Start)
		return map[string]string{"upid": upid}, err
	case "task":
		return a.Task(arg.UPID)
	case "testAPI":
		c := a.ResolveSecrets(arg.Cfg)
		return a.TestAPI(core.APICfg(c.PveAPI, c.PveToken, c.PveNode, c.PvePin))
	case "peerCert":
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return pveapi.PeerFingerprint(ctx, arg.Cfg.PveAPI)
	case "testNotify":
		c := a.ResolveSecrets(arg.Cfg) // z formularza – można sprawdzić przed zapisaniem
		t := notifyTargets(c)
		if !t.Any() {
			return nil, errors.New("wpisz adres Home Assistant, ntfy albo dane Pushovera")
		}
		title, body, prio, _ := core.Summary(a.Machines())
		errs := notify.Send(t, localize(a.Config().Lang, notify.Msg{Title: "Baldur – próba powiadomienia", Body: "Tak będzie wyglądać wiadomość:\n" + title + "\n" + body, Prio: prio, Tags: []string{"baldur"}, Click: c.PublicURL}))
		if len(errs) > 0 {
			return nil, errors.Join(errs...)
		}
		return "wysłane ✓", nil
	case "planTool":
		return a.PlanTool(arg.Tool, arg.Keys)
	case "tool":
		return nil, a.ToolSkip(arg.Tool, arg.Keys, arg.Skip)
	case "planInstall":
		return a.PlanInstall(arg.Sel)
	case "install":
		return nil, a.Install(arg.Sel)
	case "checkServices":
		go a.CheckServices()
		return nil, nil
	case "latestRelease":
		return selfupd.Latest(core.Repo, core.Version)
	case "fetchUpdate":
		if a.Mode != "web" {
			return nil, errors.New("samoaktualizacja tylko w wersji na serwerze")
		}
		if a.Busy() {
			return nil, errors.New("trwa zadanie – zaktualizuj Baldura, gdy się skończy")
		}
		return selfupd.Fetch(core.Repo, core.Version)
	case "applyUpdate":
		if a.Mode != "web" {
			return nil, errors.New("samoaktualizacja tylko w wersji na serwerze")
		}
		if a.Busy() {
			return nil, errors.New("trwa zadanie – zaktualizuj Baldura, gdy się skończy")
		}
		if err := selfupd.Apply(); err != nil {
			return nil, err
		}
		go func() { time.Sleep(700 * time.Millisecond); os.Exit(3) }() // systemd (Restart=always) uruchomi nową
		return nil, nil
	case "discardUpdate":
		selfupd.Discard()
		return nil, nil
	case "termOpen":
		return a.TermOpen(arg.Target, arg.Cols, arg.Rows)
	case "termRead":
		return a.TermRead(arg.TID, arg.From)
	case "termWrite":
		return nil, a.TermWrite(arg.TID, arg.Data)
	case "termResize":
		return nil, a.TermResize(arg.TID, arg.Cols, arg.Rows)
	case "termClose":
		return nil, a.TermClose(arg.TID)
	case "dlogOpen":
		return a.DlogOpen(arg.Target, arg.Name, arg.Tail)
	case "dlogRead":
		return a.DlogRead(arg.TID, arg.From)
	case "dlogClose":
		return nil, a.DlogClose(arg.TID)
	case "nodeOptions":
		return a.NodeOptions()
	case "nodePlan":
		return a.NodePlan(&arg.Node)
	case "nodeApply":
		return a.NodeApply(&arg.Node)
	case "ctOptions":
		return a.CtOptions(arg.ID)
	case "ctPlan":
		return a.CtPlan(&arg.Opts)
	case "ctApply":
		return a.CtApply(&arg.Opts)
	case "history":
		return a.History(), nil
	case "xterm":
		return ui.Xterm(a.Mode != "web" && a.Mode != "dev"), nil
	case "speedGet":
		return a.SpeedGet(arg.Target)
	case "diskTemps":
		return a.DiskTemps(arg.Target, arg.Range)
	case "wanGet":
		return a.WanGet(arg.Range)
	case "speedStop":
		return nil, a.SpeedStop()
	case "speedRun":
		return nil, a.SpeedRun(arg.Target)
	case "createInfo":
		return a.CreateInfo()
	case "ipFree":
		return a.IPFree(arg.IP)
	case "ipCheck":
		return a.IPCheck(arg.IP)
	case "recipeResult":
		return a.RecipeResult(), nil
	case "recipeForget":
		a.RecipeForget()
		return nil, nil
	case "createCT":
		return nil, a.CreateCT(arg.CT)
	case "storageHist":
		return a.StorageHist(arg.Name, arg.Range, arg.Act == "ct")
	case "diskPools":
		return a.DiskPools(arg.Target)
	case "diskDf":
		return a.DiskDf(arg.Target)
	case "diskGet":
		return a.DiskGet(arg.Target, arg.Path)
	case "diskStop":
		return nil, a.DiskStop()
	case "diskScan":
		return nil, a.DiskScan(arg.Target, arg.Path)
	case "setTheme":
		return nil, a.SetTheme(arg.Theme)
	case "setFont":
		return nil, a.SetFont(arg.Font)
	case "syslog":
		return a.Syslog(arg.Q, arg.Host, arg.Sev, arg.Since, arg.Before)
	case "syslogSet":
		return nil, a.SyslogSet(arg.Start, arg.Port, arg.Days)
	case "logs":
		return a.Logs(), nil
	case "readLog":
		return a.ReadLog(arg.Name)
	case "openLogDir":
		if runtime.GOOS == "windows" {
			return nil, exec.Command("explorer.exe", config.LogDir()).Start()
		}
		return nil, nil
	}
	return nil, errors.New("nieznane polecenie: " + method)
}
