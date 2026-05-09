#include <bpf/libbpf.h>
#include <errno.h>
#include <signal.h>
#include <stdio.h>
#include <string.h>
#include <unistd.h>

static volatile sig_atomic_t exiting;
static void on_signal(int sig) { exiting = sig; }

int main(int argc, char **argv)
{
	const char *path = argc > 1 ? argv[1] : "build/scx_consumer.bpf.o";
	struct bpf_object *obj = NULL;
	struct bpf_link *link = NULL;
	int err;

	libbpf_set_strict_mode(LIBBPF_STRICT_ALL);
	obj = bpf_object__open_file(path, NULL);
	err = libbpf_get_error(obj);
	if (err) {
		fprintf(stderr, "open %s: %s\n", path, strerror(-err));
		return 1;
	}
	err = bpf_object__load(obj);
	if (err) {
		fprintf(stderr, "load %s: %s\n", path, strerror(-err));
		bpf_object__close(obj);
		return 1;
	}
	struct bpf_map *ops = bpf_object__find_map_by_name(obj, "scx_direct_ops");
	if (!ops) {
		fprintf(stderr, "missing struct_ops map scx_direct_ops\n");
		bpf_object__close(obj);
		return 1;
	}
	link = bpf_map__attach_struct_ops(ops);
	err = libbpf_get_error(link);
	if (err) {
		fprintf(stderr, "attach sched_ext: %s\n", strerror(-err));
		bpf_object__close(obj);
		return 1;
	}

	signal(SIGINT, on_signal);
	signal(SIGTERM, on_signal);
	printf("scx_direct enabled\n");
	while (!exiting)
		sleep(1);

	bpf_link__destroy(link);
	bpf_object__close(obj);
	printf("scx_direct disabled\n");
	return 0;
}
