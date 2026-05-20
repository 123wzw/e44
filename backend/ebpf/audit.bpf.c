#include "vmlinux.h"
#include <bpf/bpf_helpers.h>
#include <bpf/bpf_tracing.h>
#include <bpf/bpf_endian.h>
#include <string.h>

#define MAX_PAYLOAD 4096
#define MAX_ENTRIES 65536
#define MAX_STMT_LENGTH 2048
#define TTL_NS 30000000000ULL
#define RING_BUFFER_SIZE (1 << 24)

struct query_info {
    __u64 start_time;
    __u64 stmt_id;
    __u32 conn_id;
    __u16 dport;
    __u8  has_params;
    __u8  reserved;
};

struct stmt_entry {
    __u64 last_used;
    __u32 conn_id;
    __u16 stmt_len;
    char  stmt[MAX_STMT_LENGTH];
};

struct event {
    __u64 timestamp;
    __u64 duration;
    __u64 stmt_id;
    __u32 pid;
    __u32 tid;
    __u32 uid;
    __u32 gid;
    __u32 conn_id;
    __u16 sport;
    __u16 dport;
    __u32 saddr;
    __u32 daddr;
    __u8  protocol;
    __u8  direction;
    __u8  event_type;
    __u8  payload_type;
    __u16 payload_len;
    __u16 stmt_len;
    char  payload[MAX_PAYLOAD];
    char  comm[64];
    char  stmt[MAX_STMT_LENGTH];
};

#define EVENT_TYPE_QUERY      1
#define EVENT_TYPE_RESPONSE   2
#define EVENT_TYPE_STMT_PREP  3
#define EVENT_TYPE_STMT_EXEC  4
#define EVENT_TYPE_PARAMS     5

#define PAYLOAD_TYPE_RAW      0
#define PAYLOAD_TYPE_MYSQL    1
#define PAYLOAD_TYPE_PG       2

struct {
    __uint(type, BPF_MAP_TYPE_RINGBUF);
    __uint(max_entries, RING_BUFFER_SIZE);
} events SEC(".maps");

struct {
    __uint(type, BPF_MAP_TYPE_LRU_HASH);
    __uint(key_size, sizeof(__u64));
    __uint(value_size, sizeof(struct query_info));
    __uint(max_entries, MAX_ENTRIES);
} query_start SEC(".maps");

struct {
    __uint(type, BPF_MAP_TYPE_LRU_HASH);
    __uint(key_size, sizeof(__u64));
    __uint(value_size, sizeof(struct stmt_entry));
    __uint(max_entries, MAX_ENTRIES);
} prepared_stmts SEC(".maps");

struct {
    __uint(type, BPF_MAP_TYPE_PERCPU_ARRAY);
    __uint(key_size, sizeof(__u32));
    __uint(value_size, sizeof(__u32));
    __uint(max_entries, 1);
} stats SEC(".maps");

static __always_inline int is_db_port(__u16 port) {
    return port == 3306 || port == 5432 || port == 5433;
}

static __always_inline __u32 get_conn_id(__u32 saddr, __u16 sport, __u32 daddr, __u16 dport) {
    return (saddr ^ daddr) | ((__u32)sport << 16) | dport;
}

static __always_inline __u64 get_stmt_key(__u32 conn_id, __u32 stmt_id) {
    return ((__u64)conn_id << 32) | stmt_id;
}

static __always_inline void cleanup_expired(__u64 now) {
    __u32 zero = 0;
    __u32 *cleanup_count = bpf_map_lookup_elem(&stats, &zero);
    if (!cleanup_count) return;

    if (*cleanup_count % 100 != 0) {
        (*cleanup_count)++;
        return;
    }
    (*cleanup_count)++;
}

static __always_inline void process_packet(void *ctx, struct msghdr *msg, __u8 direction) {
    struct event *event;
    struct query_info qinfo = {};
    struct query_info *existing_qinfo;
    struct stmt_entry *stmt;
    __u64 pid_tgid = bpf_get_current_pid_tgid();
    __u64 uid_gid = bpf_get_current_uid_gid();
    __u64 now = bpf_ktime_get_ns();
    struct sockaddr_in *addr;
    void *iov_base;
    __u64 iov_len;
    __u32 conn_id;
    __u16 dport = 0;
    __u32 saddr = 0, daddr = 0;
    __u16 sport = 0;

    cleanup_expired(now);

    event = bpf_ringbuf_reserve(&events, sizeof(*event), 0);
    if (!event) return;

    memset(event, 0, sizeof(*event));

    event->pid = pid_tgid >> 32;
    event->tid = pid_tgid & 0xFFFFFFFF;
    event->uid = uid_gid & 0xFFFFFFFF;
    event->gid = uid_gid >> 32;
    event->timestamp = now;
    event->direction = direction;

    bpf_get_current_comm(&event->comm, sizeof(event->comm));

    if (msg && msg->msg_name) {
        addr = (struct sockaddr_in *)msg->msg_name;
        if (addr->sin_family == AF_INET) {
            daddr = addr->sin_addr.s_addr;
            dport = bpf_ntohs(addr->sin_port);
            event->daddr = daddr;
            event->dport = dport;
        }
    }

    if (msg && msg->msg_iov && msg->msg_iovlen > 0) {
        iov_base = msg->msg_iov[0].iov_base;
        iov_len = msg->msg_iov[0].iov_len;

        if (iov_len > 0 && iov_base) {
            event->payload_len = iov_len > MAX_PAYLOAD ? MAX_PAYLOAD : iov_len;
            bpf_probe_read_user(&event->payload, event->payload_len, iov_base);

            conn_id = get_conn_id(saddr, sport, daddr, dport);
            event->conn_id = conn_id;

            if (direction == 1) {
                __u8 cmd = 0;
                if (event->payload_len >= 5) {
                    if (dport == 3306 || dport == 0) {
                        cmd = event->payload[4];
                        event->payload_type = PAYLOAD_TYPE_MYSQL;
                        
                        if (cmd == 0x16) {
                            event->event_type = EVENT_TYPE_STMT_PREP;
                            if (event->payload_len > 5) {
                                __u16 sql_len = event->payload_len - 5;
                                if (sql_len > MAX_STMT_LENGTH) sql_len = MAX_STMT_LENGTH;
                                event->stmt_len = sql_len;
                                bpf_probe_read_kernel(&event->stmt, sql_len, &event->payload[5]);
                            }
                        } else if (cmd == 0x17) {
                            event->event_type = EVENT_TYPE_STMT_EXEC;
                            if (event->payload_len >= 9) {
                                __u32 stmt_id = *(__u32 *)&event->payload[5];
                                event->stmt_id = stmt_id;
                                
                                __u64 key = get_stmt_key(conn_id, stmt_id);
                                stmt = bpf_map_lookup_elem(&prepared_stmts, &key);
                                if (stmt) {
                                    event->stmt_len = stmt->stmt_len;
                                    if (event->stmt_len > MAX_STMT_LENGTH) event->stmt_len = MAX_STMT_LENGTH;
                                    __builtin_memcpy(event->stmt, stmt->stmt, event->stmt_len);
                                    stmt->last_used = now;
                                }
                            }
                        } else if (cmd == 0x03) {
                            event->event_type = EVENT_TYPE_QUERY;
                            if (event->payload_len > 5) {
                                __u16 sql_len = event->payload_len - 5;
                                if (sql_len > MAX_STMT_LENGTH) sql_len = MAX_STMT_LENGTH;
                                event->stmt_len = sql_len;
                                bpf_probe_read_kernel(&event->stmt, sql_len, &event->payload[5]);
                            }
                        } else {
                            event->event_type = EVENT_TYPE_QUERY;
                        }
                    } else if (dport == 5432 || dport == 5433) {
                        event->payload_type = PAYLOAD_TYPE_PG;
                        __u8 msg_type = event->payload[0];
                        
                        if (msg_type == 'P') {
                            event->event_type = EVENT_TYPE_STMT_PREP;
                            __u16 pos = 5;
                            while (pos < event->payload_len && event->payload[pos] != 0) pos++;
                            pos++;
                            __u16 sql_start = pos;
                            while (pos < event->payload_len && event->payload[pos] != 0) pos++;
                            __u16 sql_len = pos - sql_start;
                            if (sql_len > MAX_STMT_LENGTH) sql_len = MAX_STMT_LENGTH;
                            event->stmt_len = sql_len;
                            if (sql_len > 0) {
                                bpf_probe_read_kernel(&event->stmt, sql_len, &event->payload[sql_start]);
                            }
                        } else if (msg_type == 'E') {
                            event->event_type = EVENT_TYPE_STMT_EXEC;
                            __u16 pos = 5;
                            while (pos < event->payload_len && event->payload[pos] != 0) pos++;
                            pos++;
                            if (pos < event->payload_len) {
                                __u32 stmt_id = event->payload[pos];
                                event->stmt_id = stmt_id;
                                __u64 key = get_stmt_key(conn_id, stmt_id);
                                stmt = bpf_map_lookup_elem(&prepared_stmts, &key);
                                if (stmt) {
                                    event->stmt_len = stmt->stmt_len;
                                    if (event->stmt_len > MAX_STMT_LENGTH) event->stmt_len = MAX_STMT_LENGTH;
                                    __builtin_memcpy(event->stmt, stmt->stmt, event->stmt_len);
                                    stmt->last_used = now;
                                }
                            }
                        } else if (msg_type == 'Q') {
                            event->event_type = EVENT_TYPE_QUERY;
                            if (event->payload_len > 5) {
                                __u16 sql_len = event->payload_len - 5;
                                if (sql_len > MAX_STMT_LENGTH) sql_len = MAX_STMT_LENGTH;
                                event->stmt_len = sql_len;
                                bpf_probe_read_kernel(&event->stmt, sql_len, &event->payload[5]);
                            }
                        } else {
                            event->event_type = EVENT_TYPE_QUERY;
                        }
                    }
                }

                qinfo.start_time = now;
                qinfo.conn_id = conn_id;
                qinfo.dport = dport;
                __u64 qkey = pid_tgid;
                bpf_map_update_elem(&query_start, &qkey, &qinfo, BPF_ANY);

                if (event->event_type == EVENT_TYPE_STMT_PREP && event->stmt_len > 0) {
                    struct stmt_entry se = {};
                    se.last_used = now;
                    se.conn_id = conn_id;
                    se.stmt_len = event->stmt_len;
                    __builtin_memcpy(se.stmt, event->stmt, event->stmt_len);
                    __u64 skey = get_stmt_key(conn_id, event->stmt_id);
                    bpf_map_update_elem(&prepared_stmts, &skey, &se, BPF_ANY);
                }

            } else {
                event->event_type = EVENT_TYPE_RESPONSE;
                
                __u64 qkey = pid_tgid;
                existing_qinfo = bpf_map_lookup_elem(&query_start, &qkey);
                if (existing_qinfo) {
                    if (now > existing_qinfo->start_time) {
                        event->duration = now - existing_qinfo->start_time;
                    }
                    event->stmt_id = existing_qinfo->stmt_id;
                    event->conn_id = existing_qinfo->conn_id;
                    
                    __u64 skey = get_stmt_key(existing_qinfo->conn_id, existing_qinfo->stmt_id);
                    stmt = bpf_map_lookup_elem(&prepared_stmts, &skey);
                    if (stmt) {
                        event->stmt_len = stmt->stmt_len;
                        if (event->stmt_len > MAX_STMT_LENGTH) event->stmt_len = MAX_STMT_LENGTH;
                        __builtin_memcpy(event->stmt, stmt->stmt, event->stmt_len);
                    }
                    
                    bpf_map_delete_elem(&query_start, &qkey);
                }
            }

            bpf_ringbuf_submit(event, 0);
            return;
        }
    }

    bpf_ringbuf_discard(event, 0);
}

SEC("tracepoint/syscalls/sys_enter_sendto")
int tracepoint_sys_enter_sendto(struct trace_event_raw_sys_enter *ctx) {
    struct msghdr msg = {};
    struct iovec iov = {};
    void *buf = (void *)ctx->args[1];
    __u64 len = ctx->args[2];
    struct sockaddr *addr = (struct sockaddr *)ctx->args[4];

    iov.iov_base = buf;
    iov.iov_len = len;
    msg.msg_iov = &iov;
    msg.msg_iovlen = 1;
    msg.msg_name = addr;
    msg.msg_namelen = sizeof(struct sockaddr_in);

    process_packet(ctx, &msg, 1);
    return 0;
}

SEC("tracepoint/syscalls/sys_enter_recvfrom")
int tracepoint_sys_enter_recvfrom(struct trace_event_raw_sys_enter *ctx) {
    struct msghdr msg = {};
    struct iovec iov = {};
    void *buf = (void *)ctx->args[1];
    __u64 len = ctx->args[2];
    struct sockaddr *addr = (struct sockaddr *)ctx->args[4];

    iov.iov_base = buf;
    iov.iov_len = len;
    msg.msg_iov = &iov;
    msg.msg_iovlen = 1;
    msg.msg_name = addr;
    msg.msg_namelen = sizeof(struct sockaddr_in);

    process_packet(ctx, &msg, 0);
    return 0;
}

SEC("tracepoint/syscalls/sys_enter_sendmsg")
int tracepoint_sys_enter_sendmsg(struct trace_event_raw_sys_enter *ctx) {
    struct msghdr *msg = (struct msghdr *)ctx->args[1];
    process_packet(ctx, msg, 1);
    return 0;
}

SEC("tracepoint/syscalls/sys_enter_recvmsg")
int tracepoint_sys_enter_recvmsg(struct trace_event_raw_sys_enter *ctx) {
    struct msghdr *msg = (struct msghdr *)ctx->args[1];
    process_packet(ctx, msg, 0);
    return 0;
}

char _license[] SEC("license") = "GPL";
