export namespace model {
	
	export class Backup {
	    name: string;
	    kind: string;
	    size: number;
	    createdAt: number;
	
	    static createFrom(source: any = {}) {
	        return new Backup(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.kind = source["kind"];
	        this.size = source["size"];
	        this.createdAt = source["createdAt"];
	    }
	}
	export class Counts {
	    todo: number;
	    doing: number;
	    done: number;
	
	    static createFrom(source: any = {}) {
	        return new Counts(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.todo = source["todo"];
	        this.doing = source["doing"];
	        this.done = source["done"];
	    }
	}
	export class DataInfo {
	    dataDir: string;
	    databasePath: string;
	    backupDir: string;
	    warning: string;
	
	    static createFrom(source: any = {}) {
	        return new DataInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.dataDir = source["dataDir"];
	        this.databasePath = source["databasePath"];
	        this.backupDir = source["backupDir"];
	        this.warning = source["warning"];
	    }
	}
	export class FileOptions {
	    mode: string;
	    targetProjectId: number;
	    newProjectName: string;
	    newProjectNameSet: boolean;
	    targetProjectName: string;
	
	    static createFrom(source: any = {}) {
	        return new FileOptions(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mode = source["mode"];
	        this.targetProjectId = source["targetProjectId"];
	        this.newProjectName = source["newProjectName"];
	        this.newProjectNameSet = source["newProjectNameSet"];
	        this.targetProjectName = source["targetProjectName"];
	    }
	}
	export class ImportCounts {
	    new: number;
	    update: number;
	    same: number;
	    off: number;
	    dup: number;
	    invalid: number;
	
	    static createFrom(source: any = {}) {
	        return new ImportCounts(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.new = source["new"];
	        this.update = source["update"];
	        this.same = source["same"];
	        this.off = source["off"];
	        this.dup = source["dup"];
	        this.invalid = source["invalid"];
	    }
	}
	export class Unrecognized {
	    line: number;
	    endLine: number;
	    text: string;
	    reason: string;
	
	    static createFrom(source: any = {}) {
	        return new Unrecognized(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.line = source["line"];
	        this.endLine = source["endLine"];
	        this.text = source["text"];
	        this.reason = source["reason"];
	    }
	}
	export class SubtaskPreview {
	    title: string;
	    done: boolean;
	    doing: boolean;
	    line: number;
	
	    static createFrom(source: any = {}) {
	        return new SubtaskPreview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.title = source["title"];
	        this.done = source["done"];
	        this.doing = source["doing"];
	        this.line = source["line"];
	    }
	}
	export class ItemPreview {
	    line: number;
	    title: string;
	    group: string;
	    status: string;
	    include: boolean;
	    locked: boolean;
	    kind: string;
	    changes: string[];
	    notes: string[];
	    invalidReason: string;
	    hasDescription: boolean;
	    subtasks: SubtaskPreview[];
	    matchedTaskId: number;
	    matchedGroup: string;
	    matchedFound: boolean;
	    isParent: boolean;
	    flattened: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ItemPreview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.line = source["line"];
	        this.title = source["title"];
	        this.group = source["group"];
	        this.status = source["status"];
	        this.include = source["include"];
	        this.locked = source["locked"];
	        this.kind = source["kind"];
	        this.changes = source["changes"];
	        this.notes = source["notes"];
	        this.invalidReason = source["invalidReason"];
	        this.hasDescription = source["hasDescription"];
	        this.subtasks = this.convertValues(source["subtasks"], SubtaskPreview);
	        this.matchedTaskId = source["matchedTaskId"];
	        this.matchedGroup = source["matchedGroup"];
	        this.matchedFound = source["matchedFound"];
	        this.isParent = source["isParent"];
	        this.flattened = source["flattened"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class FilePreview {
	    index: number;
	    name: string;
	    size: number;
	    errorKind: string;
	    error: string;
	    note: string;
	    mode: string;
	    defaultProjectName: string;
	    targetProjectId: number;
	    targetName: string;
	    willCreate: boolean;
	    targetError: string;
	    items: ItemPreview[];
	    unrecognized: Unrecognized[];
	    proseLines: number;
	    codeLines: number;
	    hintCount: number;
	    subCount: number;
	    counts: ImportCounts;
	
	    static createFrom(source: any = {}) {
	        return new FilePreview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.name = source["name"];
	        this.size = source["size"];
	        this.errorKind = source["errorKind"];
	        this.error = source["error"];
	        this.note = source["note"];
	        this.mode = source["mode"];
	        this.defaultProjectName = source["defaultProjectName"];
	        this.targetProjectId = source["targetProjectId"];
	        this.targetName = source["targetName"];
	        this.willCreate = source["willCreate"];
	        this.targetError = source["targetError"];
	        this.items = this.convertValues(source["items"], ItemPreview);
	        this.unrecognized = this.convertValues(source["unrecognized"], Unrecognized);
	        this.proseLines = source["proseLines"];
	        this.codeLines = source["codeLines"];
	        this.hintCount = source["hintCount"];
	        this.subCount = source["subCount"];
	        this.counts = this.convertValues(source["counts"], ImportCounts);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class FocusSession {
	    id: number;
	    taskId: number;
	    taskTitle: string;
	    projectId: number;
	    projectName: string;
	    startedAt: number;
	    endedAt: number;
	    plannedSeconds: number;
	    durationSeconds: number;
	    completed: boolean;
	
	    static createFrom(source: any = {}) {
	        return new FocusSession(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.taskId = source["taskId"];
	        this.taskTitle = source["taskTitle"];
	        this.projectId = source["projectId"];
	        this.projectName = source["projectName"];
	        this.startedAt = source["startedAt"];
	        this.endedAt = source["endedAt"];
	        this.plannedSeconds = source["plannedSeconds"];
	        this.durationSeconds = source["durationSeconds"];
	        this.completed = source["completed"];
	    }
	}
	export class FocusStats {
	    todaySeconds: number;
	    weekSeconds: number;
	    todayCount: number;
	
	    static createFrom(source: any = {}) {
	        return new FocusStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.todaySeconds = source["todaySeconds"];
	        this.weekSeconds = source["weekSeconds"];
	        this.todayCount = source["todayCount"];
	    }
	}
	
	export class ImportFile {
	    name: string;
	    data: number[];
	
	    static createFrom(source: any = {}) {
	        return new ImportFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.data = source["data"];
	    }
	}
	export class ImportFileResult {
	    name: string;
	    project: string;
	    created: boolean;
	    error: string;
	    new: number;
	    update: number;
	    same: number;
	    off: number;
	    dup: number;
	    invalid: number;
	
	    static createFrom(source: any = {}) {
	        return new ImportFileResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.project = source["project"];
	        this.created = source["created"];
	        this.error = source["error"];
	        this.new = source["new"];
	        this.update = source["update"];
	        this.same = source["same"];
	        this.off = source["off"];
	        this.dup = source["dup"];
	        this.invalid = source["invalid"];
	    }
	}
	export class ImportResult {
	    files: ImportFileResult[];
	    touchedTaskIds: number[];
	
	    static createFrom(source: any = {}) {
	        return new ImportResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.files = this.convertValues(source["files"], ImportFileResult);
	        this.touchedTaskIds = source["touchedTaskIds"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ItemPick {
	    fileIndex: number;
	    line: number;
	    include: boolean;
	    status: string;
	
	    static createFrom(source: any = {}) {
	        return new ItemPick(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.fileIndex = source["fileIndex"];
	        this.line = source["line"];
	        this.include = source["include"];
	        this.status = source["status"];
	    }
	}
	
	export class NewTask {
	    projectId: number;
	    title: string;
	    group: string;
	
	    static createFrom(source: any = {}) {
	        return new NewTask(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.projectId = source["projectId"];
	        this.title = source["title"];
	        this.group = source["group"];
	    }
	}
	export class Preview {
	    files: FilePreview[];
	    totals: ImportCounts;
	    canApply: boolean;
	    blockers: string[];
	
	    static createFrom(source: any = {}) {
	        return new Preview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.files = this.convertValues(source["files"], FilePreview);
	        this.totals = this.convertValues(source["totals"], ImportCounts);
	        this.canApply = source["canApply"];
	        this.blockers = source["blockers"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Project {
	    id: number;
	    name: string;
	    color: string;
	    icon: string;
	    archived: boolean;
	    sort: number;
	    createdAt: number;
	    updatedAt: number;
	    counts: Counts;
	
	    static createFrom(source: any = {}) {
	        return new Project(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.color = source["color"];
	        this.icon = source["icon"];
	        this.archived = source["archived"];
	        this.sort = source["sort"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	        this.counts = this.convertValues(source["counts"], Counts);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Settings {
	    theme: string;
	    soundEnabled: boolean;
	    onboardingDone: boolean;
	    focusTaskId: number;
	    focusDate: string;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.theme = source["theme"];
	        this.soundEnabled = source["soundEnabled"];
	        this.onboardingDone = source["onboardingDone"];
	        this.focusTaskId = source["focusTaskId"];
	        this.focusDate = source["focusDate"];
	    }
	}
	export class Subtask {
	    id: number;
	    taskId: number;
	    title: string;
	    done: boolean;
	    sort: number;
	
	    static createFrom(source: any = {}) {
	        return new Subtask(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.taskId = source["taskId"];
	        this.title = source["title"];
	        this.done = source["done"];
	        this.sort = source["sort"];
	    }
	}
	export class Task {
	    id: number;
	    projectId: number;
	    title: string;
	    description: string;
	    status: string;
	    group: string;
	    sort: number;
	    sourceType: string;
	    sourceFile: string;
	    sourceLine: number;
	    sourceAt: number;
	    assignee: string;
	    createdAt: number;
	    startedAt: number;
	    completedAt: number;
	    updatedAt: number;
	    version: number;
	    dueAt: number;
	    remindAt: number;
	    priority: string;
	    recurrence: string;
	    deletedAt: number;
	    recurrenceParentId: number;
	    subtasks: Subtask[];
	
	    static createFrom(source: any = {}) {
	        return new Task(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.projectId = source["projectId"];
	        this.title = source["title"];
	        this.description = source["description"];
	        this.status = source["status"];
	        this.group = source["group"];
	        this.sort = source["sort"];
	        this.sourceType = source["sourceType"];
	        this.sourceFile = source["sourceFile"];
	        this.sourceLine = source["sourceLine"];
	        this.sourceAt = source["sourceAt"];
	        this.assignee = source["assignee"];
	        this.createdAt = source["createdAt"];
	        this.startedAt = source["startedAt"];
	        this.completedAt = source["completedAt"];
	        this.updatedAt = source["updatedAt"];
	        this.version = source["version"];
	        this.dueAt = source["dueAt"];
	        this.remindAt = source["remindAt"];
	        this.priority = source["priority"];
	        this.recurrence = source["recurrence"];
	        this.deletedAt = source["deletedAt"];
	        this.recurrenceParentId = source["recurrenceParentId"];
	        this.subtasks = this.convertValues(source["subtasks"], Subtask);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class StatusChange {
	    task: Task;
	    undoToken: string;
	    nextTaskId: number;
	    nextDueAt: number;
	
	    static createFrom(source: any = {}) {
	        return new StatusChange(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.task = this.convertValues(source["task"], Task);
	        this.undoToken = source["undoToken"];
	        this.nextTaskId = source["nextTaskId"];
	        this.nextDueAt = source["nextDueAt"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	
	export class TaskPatch {
	    title?: string;
	    description?: string;
	    group?: string;
	    projectId?: number;
	    dueAt?: number;
	    remindAt?: number;
	    priority?: string;
	    recurrence?: string;
	
	    static createFrom(source: any = {}) {
	        return new TaskPatch(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.title = source["title"];
	        this.description = source["description"];
	        this.group = source["group"];
	        this.projectId = source["projectId"];
	        this.dueAt = source["dueAt"];
	        this.remindAt = source["remindAt"];
	        this.priority = source["priority"];
	        this.recurrence = source["recurrence"];
	    }
	}

}

