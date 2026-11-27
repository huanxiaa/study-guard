export namespace coach {
	
	export class Verdict {
	    status: string;
	    confidence: number;
	    headline: string;
	    issue: string;
	    hint: string;
	    interrupt: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Verdict(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.status = source["status"];
	        this.confidence = source["confidence"];
	        this.headline = source["headline"];
	        this.issue = source["issue"];
	        this.hint = source["hint"];
	        this.interrupt = source["interrupt"];
	    }
	}

}

export namespace guard {
	
	export class Status {
	    running: boolean;
	    // Go type: time
	    startAt: any;
	    // Go type: time
	    lastRun: any;
	    // Go type: time
	    nextRun: any;
	    checks: number;
	    alerts: number;
	    idleStreak: number;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.running = source["running"];
	        this.startAt = this.convertValues(source["startAt"], null);
	        this.lastRun = this.convertValues(source["lastRun"], null);
	        this.nextRun = this.convertValues(source["nextRun"], null);
	        this.checks = source["checks"];
	        this.alerts = source["alerts"];
	        this.idleStreak = source["idleStreak"];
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

}

export namespace store {
	
	export class Config {
	    goal: string;
	    plan: string;
	    projectDir: string;
	    apiKey: string;
	    model: string;
	    intervalMin: number;
	    minConfidence: number;
	    maxDiffChars: number;
	
	    static createFrom(source: any = {}) {
	        return new Config(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.goal = source["goal"];
	        this.plan = source["plan"];
	        this.projectDir = source["projectDir"];
	        this.apiKey = source["apiKey"];
	        this.model = source["model"];
	        this.intervalMin = source["intervalMin"];
	        this.minConfidence = source["minConfidence"];
	        this.maxDiffChars = source["maxDiffChars"];
	    }
	}
	export class Record {
	    // Go type: time
	    at: any;
	    winTitle: string;
	    editFile: string;
	    skipped: boolean;
	    error: string;
	    verdict: coach.Verdict;
	
	    static createFrom(source: any = {}) {
	        return new Record(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.at = this.convertValues(source["at"], null);
	        this.winTitle = source["winTitle"];
	        this.editFile = source["editFile"];
	        this.skipped = source["skipped"];
	        this.error = source["error"];
	        this.verdict = this.convertValues(source["verdict"], coach.Verdict);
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

}

