export interface paths {
    "/health": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get: operations["getHealth"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/sessions": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post: operations["createSession"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/sessions/current": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        delete: operations["deleteCurrentSession"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/me": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get: operations["getMe"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/me/password": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post: operations["changeMyPassword"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/me/tokens": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get: operations["listMyTokens"];
        put?: never;
        post: operations["createMyToken"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/me/tokens/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        delete: operations["deleteMyToken"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/gavelspaces": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get: operations["listGavelspaces"];
        put?: never;
        post: operations["createGavelspace"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/gavelspaces/{name}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                name: components["parameters"]["GavelspaceName"];
            };
            cookie?: never;
        };
        get: operations["getGavelspace"];
        put?: never;
        post?: never;
        delete: operations["deleteGavelspace"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/gavelspaces/{name}/declaration": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                name: components["parameters"]["GavelspaceName"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        post: operations["declareGavelspace"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/gavelspaces/{name}/projects": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                name: components["parameters"]["GavelspaceName"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        post: operations["registerGavelspaceProject"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/gavelspaces/{name}/projects/{project_id}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                name: components["parameters"]["GavelspaceName"];
                project_id: string;
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        delete: operations["removeGavelspaceProject"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/projects": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get: operations["listProjects"];
        put?: never;
        post: operations["createProject"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/projects/{key}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                key: components["parameters"]["ProjectKey"];
            };
            cookie?: never;
        };
        get: operations["getProject"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/projects/{key}/quality-gate": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                key: components["parameters"]["ProjectKey"];
            };
            cookie?: never;
        };
        get?: never;
        put: operations["updateProjectQualityGate"];
        post: operations["adoptProjectQualityGate"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/projects/{key}/default-branch": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                key: components["parameters"]["ProjectKey"];
            };
            cookie?: never;
        };
        get?: never;
        put: operations["updateProjectDefaultBranch"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/projects/{key}/languages": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                key: components["parameters"]["ProjectKey"];
            };
            cookie?: never;
        };
        get?: never;
        put: operations["updateProjectLanguages"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/projects/{key}/casefiles": {
        parameters: {
            query?: {
                limit?: components["parameters"]["Limit"];
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path: {
                key: components["parameters"]["ProjectKey"];
            };
            cookie?: never;
        };
        get: operations["listProjectCaseFiles"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/projects/{key}/pleadings": {
        parameters: {
            query?: {
                limit?: components["parameters"]["Limit"];
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path: {
                key: components["parameters"]["ProjectKey"];
            };
            cookie?: never;
        };
        get: operations["listProjectPleadings"];
        put?: never;
        post: operations["fileProjectPleading"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/projects/{key}/baseline": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                key: components["parameters"]["ProjectKey"];
            };
            cookie?: never;
        };
        get: operations["getProjectBaseline"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/pleadings": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get: operations["listPleadings"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/pleadings/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["PleadingID"];
            };
            cookie?: never;
        };
        get: operations["getPleading"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/casefiles": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get: operations["listCaseFiles"];
        put?: never;
        post: operations["createCaseFile"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/casefiles/{id}/evidence": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["CaseFileID"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        post: operations["ingestCaseFileEvidence"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/casefiles/{id}/finalize": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["CaseFileID"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        post: operations["finalizeCaseFile"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/casefiles/{id}/source": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["CaseFileID"];
            };
            cookie?: never;
        };
        get: operations["getCaseFileSource"];
        put?: never;
        post: operations["uploadCaseFileSource"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/casefiles/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["CaseFileID"];
            };
            cookie?: never;
        };
        get: operations["getCaseFile"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/findings": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get: operations["listFindings"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/findings/history": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get: operations["getFindingsHistory"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/search": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get: operations["search"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/users": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get: operations["listUsers"];
        put?: never;
        post: operations["createUser"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/users/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch: operations["updateUser"];
        trace?: never;
    };
    "/admin/users/{id}/password": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post: operations["setUserPassword"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/users/{id}/tokens": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get: operations["listUserTokens"];
        put?: never;
        post?: never;
        delete: operations["revokeUserTokens"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
}
export type webhooks = Record<string, never>;
export interface components {
    schemas: {
        Problem: {
            type: string;
            title: string;
            status: number;
            detail?: string;
            instance?: string;
            missing_permission?: boolean;
        };
        Health: {
            status: "ok";
        };
        Me: {
            id: string;
            email: string;
            display_name: string;
            role: "admin" | "maintainer" | "viewer";
            permissions: ("view_results" | "read_for_judging" | "submit_results" | "sync_projects" | "administer_projects" | "manage_people" | "make_administrators" | "manage_own_credentials")[];
            tenant_id: string;
            must_change_password: boolean;
        };
        LoginRequest: {
            tenant?: string;
            email: string;
            password: string;
        };
        ChangePasswordRequest: {
            current_password: string;
            new_password: string;
        };
        CreateTokenRequest: {
            name: string;
            scopes: ("ingest" | "read" | "project_sync" | "admin")[];
            expires_in_days?: number;
        };
        CreatedToken: {
            id: string;
            name: string;
            scopes: string[];
            token: string;
            prefix: string;
        };
        TokenSummary: {
            id: string;
            name: string;
            prefix: string;
            scopes: string[];
            created_at: string;
            last_used_at?: string | null;
            expires_at?: string | null;
            is_revoked: boolean;
            is_expired: boolean;
        };
        TokenList: {
            items: components["schemas"]["TokenSummary"][];
            next_cursor: string | null;
        };
        CreateUserRequest: {
            email: string;
            display_name: string;
            password: string;
            role: "admin" | "maintainer" | "viewer";
        };
        CreatedUser: {
            id: string;
            email: string;
            role: "admin" | "maintainer" | "viewer";
        };
        Gavelspace: {
            name: string;
            project_count: number;
            created_at: string;
        };
        GavelspaceDetail: {
            name: string;
            projects: components["schemas"]["GavelspaceProject"][];
            created_at: string;
        };
        GavelspaceProject: {
            id: string;
            key: string;
            name: string;
            default_branch: string;
            analysed_branch?: string;
            latest_verdict: string;
            judged_by_gate: boolean;
        };
        GavelspaceList: {
            items: components["schemas"]["Gavelspace"][];
            next_cursor: string | null;
        };
        CreateGavelspaceRequest: {
            name: string;
        };
        CreatedGavelspace: {
            name: string;
        };
        RegisterGavelspaceProjectRequest: {
            project_id: string;
        };
        Project: {
            id: string;
            key: string;
            name: string;
            default_branch: string;
            analysed_branch?: string;
            latest_verdict: string;
            judged_by_gate: boolean;
            total_findings: number | null;
            created_at: string;
        };
        ProjectDetail: {
            id: string;
            key: string;
            name: string;
            default_branch: string;
            analysed_branch?: string;
            latest_verdict: string;
            judged_by_gate: boolean;
            total_findings: number | null;
            created_at: string;
            target_pattern: string;
            languages: string[];
            quality_gate_rules: components["schemas"]["ProjectRuleView"][];
            quality_gate_decided: boolean;
            severity_counts: {
                [key: string]: number;
            } | null;
        };
        ProjectRuleView: {
            subtype: string;
            strategy_type: string;
            strategy: components["schemas"]["QualityGateStrategy"];
            min_resolved?: number;
            min_delta?: number;
        };
        ProjectList: {
            items: components["schemas"]["Project"][];
            next_cursor: string | null;
        };
        CreateProjectRequest: {
            key: string;
            name: string;
            target_pattern?: string;
            default_branch?: string;
        };
        CreatedProject: {
            project_id: string;
        };
        QualityGate: {
            rules: components["schemas"]["QualityGateRule"][];
        };
        QualityGateRule: {
            subtype: string;
            strategy: components["schemas"]["QualityGateStrategy"];
            min_resolved?: number;
            min_delta?: number;
        };
        QualityGateStrategy: {
            type: "count_by_severity" | "zero_tolerance" | "min_percentage" | "forbidden_list" | "max_violations" | "min_new_code_coverage";
            count_by_severity?: components["schemas"]["CountBySeverityStrategy"];
            min_percentage?: components["schemas"]["MinPercentageStrategy"];
            forbidden_list?: components["schemas"]["ForbiddenListStrategy"];
            max_violations?: components["schemas"]["MaxViolationsStrategy"];
            min_new_code_coverage?: components["schemas"]["MinNewCodeCoverageStrategy"];
        };
        CountBySeverityStrategy: {
            max_error: number;
            max_warning: number;
            max_note: number;
        };
        MinPercentageStrategy: {
            min: number;
        };
        ForbiddenListStrategy: {
            forbidden: string[];
        };
        MaxViolationsStrategy: {
            max: number;
        };
        MinNewCodeCoverageStrategy: {
            min: number;
        };
        UpdateLanguagesRequest: {
            languages: string[];
        };
        CaseFile: {
            id: string;
            project_id: string;
            project_key: string;
            incomplete: boolean;
            commit_sha: string;
            branch: string;
            started_at: string;
            verdict_outcome: string;
            judged_by_gate: boolean;
            total_findings: number | null;
            new_findings: number;
            existing_findings: number;
            resolved_findings: number;
            coverage_percent?: number | null;
            absolute: boolean;
            created_at: string;
            scope?: components["schemas"]["RunScope"];
        };
        CaseFileDetail: components["schemas"]["CaseFile"] & {
            evidences: components["schemas"]["Evidence"][];
            rulings: components["schemas"]["Ruling"][];
        };
        Evidence: {
            id: string;
            subtype: string;
            source: string;
            collected_at: string;
        };
        Ruling: {
            subtype: string;
            passed: boolean;
            detail: string;
            state?: string;
            failed_for_what_is_new?: boolean;
            conditions?: components["schemas"]["RulingCondition"][];
        };
        CaseFileList: {
            items: components["schemas"]["CaseFile"][];
            next_cursor: string | null;
        };
        Finding: {
            tool: string;
            rule_id: string;
            severity: string;
            file_path: string;
            line: number;
            message: string;
            fingerprint: string;
            status: string;
            source: string;
            commit_sha: string;
            branch: string;
            project_key: string;
            casefile_id: string;
        };
        FindingList: {
            items: components["schemas"]["Finding"][];
            next_cursor: string | null;
        };
        FindingsHistory: {
            items: components["schemas"]["FindingsDay"][];
        };
        FindingsDay: {
            day: string;
            total_findings: number | null;
            former_branches?: string[];
        };
        Baseline: {
            branch?: string;
            fingerprints: string[];
            fingerprints_by_subtype?: {
                [key: string]: string[];
            };
            architecture_ids: string[];
            architecture_known?: boolean;
            coverage_percent?: number | null;
            coverage_scope?: {
                pattern: string;
                excludes?: string[];
            };
            coverage_has_files?: boolean;
            finding_origins?: {
                [key: string]: components["schemas"]["FindingOrigin"];
            };
            violation_origins?: {
                [key: string]: components["schemas"]["ViolationOrigin"];
            };
            has_previous: boolean;
        };
        FinalizeCaseFileRequest: {
            tests: "passed" | "failed" | "incomplete" | "not_run";
            coverage_gap?: "tests_failed" | "no_tests" | "no_data";
            new_code_gap?: boolean;
            failed_tests?: string[];
            not_looked_at?: components["schemas"]["NotLookedAt"][];
        };
        Pleading: {
            id: string;
            project_id: string;
            project_key: string;
            number: number;
            title: string;
            petitioner: string;
            source_branch: string;
            target_branch: string;
            commit_sha: string;
            case_file_id: string | null;
            gate_result?: components["schemas"]["GateResult"];
            created_at: string;
            updated_at: string;
        };
        GateResult: {
            passed: boolean;
            judged_by_gate: boolean;
            conditions?: components["schemas"]["GateCondition"][];
        };
        GateCondition: {
            label: string;
            operator: string;
            value: string;
            threshold: string;
            state: string;
        };
        PleadingList: {
            items: components["schemas"]["Pleading"][];
            next_cursor: string | null;
        };
        FilePleadingRequest: {
            number: number;
            title: string;
            petitioner: string;
            source_branch: string;
            target_branch: string;
            commit_sha: string;
            run_branch: string;
        };
        FiledPleading: {
            pleading_id: string;
        };
        SearchResult: {
            type: "project" | "casefile" | "finding";
            id: string;
            title: string;
            subtitle: string;
            project_key: string;
            case_file_id?: string;
        };
        SearchResults: {
            results: components["schemas"]["SearchResult"][];
        };
        UploadCaseFileSourceRequest: {
            files: components["schemas"]["SourceFile"][];
        };
        SourceFile: {
            path: string;
            content: string;
        };
        CaseFileSource: {
            content: string;
            coverage: components["schemas"]["FileCoverageData"];
        };
        FileCoverageData: {
            covered_lines: number[];
            uncovered_lines: number[];
        } | null;
        CreateCaseFileRequest: {
            project_id: string;
            commit_sha: string;
            branch: string;
            gavelspace?: string;
            started_at?: string;
            fresh_evaluation?: boolean;
            scope?: components["schemas"]["RunScope"];
        };
        CreatedCaseFile: {
            case_file_id: string;
        };
        IngestEvidenceRequest: {
            id?: string;
            subtype: "code_quality" | "complexity" | "sast" | "secrets" | "malware" | "dast" | "sca" | "coverage" | "new_code_coverage" | "license" | "architecture" | "tool_execution";
            source: string;
            collected_at: string;
            findings?: components["schemas"]["IngestFinding"][] | null;
            coverage?: components["schemas"]["IngestCoverage"];
            new_code_coverage?: components["schemas"]["IngestNewCodeCoverage"];
            license?: components["schemas"]["IngestLicense"];
            architecture?: components["schemas"]["IngestArchitecture"];
            tool_execution?: components["schemas"]["IngestToolExecution"];
        };
        IngestedEvidence: {
            evidence_id: string;
        };
        IngestFinding: {
            tool: string;
            rule_id: string;
            severity: string;
            file_path: string;
            line: number;
            message: string;
            fingerprint: string;
            provenance?: "catalog" | "bridge";
        };
        IngestCoverage: {
            total_lines: number;
            covered_lines: number;
            by_language?: components["schemas"]["IngestLanguageStats"][];
            by_file?: components["schemas"]["IngestFileCoverage"][] | null;
            untested_files?: string[];
        };
        IngestLanguageStats: {
            language: string;
            total_lines: number;
            covered_lines: number;
        };
        IngestNewCodeCoverage: {
            covered_lines: number;
            coverable_lines: number;
            unmeasured_files?: string[];
            uncovered_files?: string[];
        };
        IngestLicense: {
            dependencies: components["schemas"]["IngestDependency"][];
        };
        IngestDependency: {
            name: string;
            version: string;
            license: string;
        };
        IngestArchitecture: {
            violations: components["schemas"]["IngestViolation"][];
        };
        IngestViolation: {
            rule: string;
            source_pkg: string;
            target_pkg: string;
            source_layer?: string;
            target_layer?: string;
            message: string;
        };
        FinalizedCaseFile: {
            case_file_id: string;
            verdict: components["schemas"]["Verdict"];
            counters: components["schemas"]["AnalysisCounters"];
        };
        Verdict: {
            outcome: "pass" | "fail";
            rulings?: components["schemas"]["Ruling"][];
            evaluated_at: string;
        };
        AnalysisCounters: {
            findings_count: number;
            coverage_percent: number | null;
            new_count: number;
            existing_count: number;
            resolved_count: number;
            has_tracking: boolean;
        };
        DeclareGavelspaceRequest: {
            project_keys: string[];
        };
        DeclaredGavelspace: {
            created: boolean;
            added: string[];
        };
        UpdateDefaultBranchRequest: {
            default_branch: string;
        };
        RunScope: {
            pattern: string;
            excludes?: string[];
        };
        FindingOrigin: {
            source?: string;
            file?: string;
        };
        ViolationOrigin: {
            source?: string;
            directory?: string;
        };
        IngestFileCoverage: {
            file_path: string;
            covered_lines: number[];
            uncovered_lines: number[];
        };
        IngestToolFailure: {
            tool: string;
            reason: string;
            degraded: boolean;
            provenance?: "catalog" | "bridge";
        };
        IngestToolExecution: {
            failures: components["schemas"]["IngestToolFailure"][];
        };
        NotLookedAt: {
            source: string;
            place: string;
        };
        RulingCondition: {
            name: string;
            operator: "at_most" | "at_least";
            measured: number;
            limit: number;
            unit: "count" | "percent";
            passed: boolean;
        };
        UserSummary: {
            id: string;
            email: string;
            display_name: string;
            role: "admin" | "maintainer" | "viewer";
            is_active: boolean;
            pending: boolean;
            created_at: string;
        };
        UserList: {
            items: components["schemas"]["UserSummary"][];
            next_cursor: string | null;
            total: number;
        };
        UpdateUserRequest: {
            role?: "admin" | "maintainer" | "viewer";
            is_active?: boolean;
        };
        TemporaryPasswordRequest: {
            password: string;
        };
        RevokedTokens: {
            revoked: number;
        };
    };
    responses: {
        BadRequest: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/json": components["schemas"]["Problem"];
            };
        };
        Unauthorized: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/json": components["schemas"]["Problem"];
            };
        };
        Forbidden: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/json": components["schemas"]["Problem"];
            };
        };
        NotFound: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/json": components["schemas"]["Problem"];
            };
        };
        InvalidCredentials: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/json": components["schemas"]["Problem"];
            };
        };
        CurrentPasswordIncorrect: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/json": components["schemas"]["Problem"];
            };
        };
        PayloadTooLarge: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/problem+json": components["schemas"]["Problem"];
            };
        };
    };
    parameters: {
        Limit: number;
        Cursor: string;
        GavelspaceName: string;
        ProjectKey: string;
        PleadingID: string;
        CaseFileID: string;
        UserID: string;
    };
    requestBodies: never;
    headers: never;
    pathItems: never;
}
export type $defs = Record<string, never>;
export interface operations {
    getHealth: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Health"];
                };
            };
        };
    };
    createSession: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["LoginRequest"];
            };
        };
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Me"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["InvalidCredentials"];
            413: components["responses"]["PayloadTooLarge"];
        };
    };
    deleteCurrentSession: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Unauthorized"];
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Problem"];
                };
            };
        };
    };
    getMe: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Me"];
                };
            };
            401: components["responses"]["Unauthorized"];
        };
    };
    changeMyPassword: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ChangePasswordRequest"];
            };
        };
        responses: {
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["CurrentPasswordIncorrect"];
            403: components["responses"]["Forbidden"];
            413: components["responses"]["PayloadTooLarge"];
        };
    };
    listMyTokens: {
        parameters: {
            query?: {
                limit?: components["parameters"]["Limit"];
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["TokenList"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
        };
    };
    createMyToken: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateTokenRequest"];
            };
        };
        responses: {
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CreatedToken"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Problem"];
                };
            };
            413: components["responses"]["PayloadTooLarge"];
        };
    };
    deleteMyToken: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Problem"];
                };
            };
            404: components["responses"]["NotFound"];
        };
    };
    listGavelspaces: {
        parameters: {
            query?: {
                limit?: components["parameters"]["Limit"];
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GavelspaceList"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
        };
    };
    createGavelspace: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateGavelspaceRequest"];
            };
        };
        responses: {
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CreatedGavelspace"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Problem"];
                };
            };
            413: components["responses"]["PayloadTooLarge"];
        };
    };
    getGavelspace: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                name: components["parameters"]["GavelspaceName"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GavelspaceDetail"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
        };
    };
    deleteGavelspace: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                name: components["parameters"]["GavelspaceName"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
        };
    };
    declareGavelspace: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                name: components["parameters"]["GavelspaceName"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["DeclareGavelspaceRequest"];
            };
        };
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["DeclaredGavelspace"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Problem"];
                };
            };
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Problem"];
                };
            };
            413: components["responses"]["PayloadTooLarge"];
        };
    };
    registerGavelspaceProject: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                name: components["parameters"]["GavelspaceName"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["RegisterGavelspaceProjectRequest"];
            };
        };
        responses: {
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Problem"];
                };
            };
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Problem"];
                };
            };
            413: components["responses"]["PayloadTooLarge"];
        };
    };
    removeGavelspaceProject: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                name: components["parameters"]["GavelspaceName"];
                project_id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
        };
    };
    listProjects: {
        parameters: {
            query?: {
                limit?: components["parameters"]["Limit"];
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ProjectList"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
        };
    };
    createProject: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateProjectRequest"];
            };
        };
        responses: {
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CreatedProject"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Problem"];
                };
            };
            413: components["responses"]["PayloadTooLarge"];
        };
    };
    getProject: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                key: components["parameters"]["ProjectKey"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ProjectDetail"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
        };
    };
    updateProjectQualityGate: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                key: components["parameters"]["ProjectKey"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["QualityGate"];
            };
        };
        responses: {
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Problem"];
                };
            };
            413: components["responses"]["PayloadTooLarge"];
        };
    };
    adoptProjectQualityGate: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                key: components["parameters"]["ProjectKey"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["QualityGate"];
            };
        };
        responses: {
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Problem"];
                };
            };
            413: components["responses"]["PayloadTooLarge"];
        };
    };
    updateProjectDefaultBranch: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                key: components["parameters"]["ProjectKey"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateDefaultBranchRequest"];
            };
        };
        responses: {
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Problem"];
                };
            };
            413: components["responses"]["PayloadTooLarge"];
        };
    };
    updateProjectLanguages: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                key: components["parameters"]["ProjectKey"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateLanguagesRequest"];
            };
        };
        responses: {
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Problem"];
                };
            };
            413: components["responses"]["PayloadTooLarge"];
        };
    };
    listProjectCaseFiles: {
        parameters: {
            query?: {
                limit?: components["parameters"]["Limit"];
                cursor?: components["parameters"]["Cursor"];
                branch?: string;
                only_state?: boolean;
            };
            header?: never;
            path: {
                key: components["parameters"]["ProjectKey"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CaseFileList"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
        };
    };
    listProjectPleadings: {
        parameters: {
            query?: {
                limit?: components["parameters"]["Limit"];
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path: {
                key: components["parameters"]["ProjectKey"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["PleadingList"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
        };
    };
    fileProjectPleading: {
        parameters: {
            query?: {
                limit?: components["parameters"]["Limit"];
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path: {
                key: components["parameters"]["ProjectKey"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["FilePleadingRequest"];
            };
        };
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["FiledPleading"];
                };
            };
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["FiledPleading"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Problem"];
                };
            };
            413: components["responses"]["PayloadTooLarge"];
        };
    };
    getProjectBaseline: {
        parameters: {
            query?: {
                branch?: string;
                gavelspace?: string;
            };
            header?: never;
            path: {
                key: components["parameters"]["ProjectKey"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Baseline"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Problem"];
                };
            };
        };
    };
    listPleadings: {
        parameters: {
            query?: {
                limit?: components["parameters"]["Limit"];
                cursor?: components["parameters"]["Cursor"];
                project_id?: string;
                gavelspace?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["PleadingList"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Problem"];
                };
            };
        };
    };
    getPleading: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["PleadingID"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Pleading"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
        };
    };
    listCaseFiles: {
        parameters: {
            query?: {
                limit?: components["parameters"]["Limit"];
                cursor?: components["parameters"]["Cursor"];
                project_id?: string;
                gavelspace?: string;
                branch?: string;
                only_state?: boolean;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CaseFileList"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Problem"];
                };
            };
        };
    };
    createCaseFile: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateCaseFileRequest"];
            };
        };
        responses: {
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CreatedCaseFile"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Problem"];
                };
            };
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Problem"];
                };
            };
            413: components["responses"]["PayloadTooLarge"];
        };
    };
    ingestCaseFileEvidence: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["CaseFileID"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["IngestEvidenceRequest"];
            };
        };
        responses: {
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["IngestedEvidence"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Problem"];
                };
            };
            413: components["responses"]["PayloadTooLarge"];
        };
    };
    finalizeCaseFile: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["CaseFileID"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["FinalizeCaseFileRequest"];
            };
        };
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["FinalizedCaseFile"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Problem"];
                };
            };
            413: components["responses"]["PayloadTooLarge"];
        };
    };
    getCaseFileSource: {
        parameters: {
            query: {
                path: string;
            };
            header?: never;
            path: {
                id: components["parameters"]["CaseFileID"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CaseFileSource"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
        };
    };
    uploadCaseFileSource: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["CaseFileID"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UploadCaseFileSourceRequest"];
            };
        };
        responses: {
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Problem"];
                };
            };
            413: components["responses"]["PayloadTooLarge"];
        };
    };
    getCaseFile: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["CaseFileID"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CaseFileDetail"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
        };
    };
    listFindings: {
        parameters: {
            query?: {
                limit?: components["parameters"]["Limit"];
                cursor?: components["parameters"]["Cursor"];
                project_id?: string;
                casefile_id?: string;
                gavelspace?: string;
                tool?: string;
                severity?: "error" | "warning" | "note";
                status?: "new" | "existing" | "not_compared";
                file_path?: string;
                fingerprint?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["FindingList"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Problem"];
                };
            };
        };
    };
    getFindingsHistory: {
        parameters: {
            query: {
                gavelspace: string;
                days?: number;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["FindingsHistory"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Problem"];
                };
            };
        };
    };
    search: {
        parameters: {
            query?: {
                q?: string;
                limit?: number;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["SearchResults"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
        };
    };
    listUsers: {
        parameters: {
            query?: {
                q?: string;
                limit?: components["parameters"]["Limit"];
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UserList"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
        };
    };
    createUser: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateUserRequest"];
            };
        };
        responses: {
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CreatedUser"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Problem"];
                };
            };
            413: components["responses"]["PayloadTooLarge"];
        };
    };
    updateUser: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateUserRequest"];
            };
        };
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UserSummary"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Problem"];
                };
            };
            413: components["responses"]["PayloadTooLarge"];
        };
    };
    setUserPassword: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["UserID"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["TemporaryPasswordRequest"];
            };
        };
        responses: {
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Problem"];
                };
            };
            413: components["responses"]["PayloadTooLarge"];
        };
    };
    listUserTokens: {
        parameters: {
            query?: {
                limit?: components["parameters"]["Limit"];
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path: {
                id: components["parameters"]["UserID"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["TokenList"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
        };
    };
    revokeUserTokens: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["UserID"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RevokedTokens"];
                };
            };
            400: components["responses"]["BadRequest"];
            401: components["responses"]["Unauthorized"];
            403: components["responses"]["Forbidden"];
            404: components["responses"]["NotFound"];
        };
    };
}
