//go:build android

package main

/*
#define _GNU_SOURCE
#include <errno.h>
#include <pthread.h>
#include <signal.h>
#include <stddef.h>
#include <string.h>
#include <ucontext.h>

#ifndef SYS_SECCOMP
#define SYS_SECCOMP 1
#endif

static struct sigaction tsnet_old_sigsys_action;
static pthread_once_t tsnet_sigsys_once = PTHREAD_ONCE_INIT;

static void tsnet_sigsys_handler(int signo, siginfo_t *info, void *context) {
	if (info != NULL && info->si_code == SYS_SECCOMP && context != NULL) {
		ucontext_t *uc = (ucontext_t *)context;
		// Linux SECCOMP_RET_TRAP already leaves PC pointing after the syscall
		// instruction; only set the return register to -ENOSYS so callers fall
		// back cleanly instead of terminating the process on Android < 12 /
		// HarmonyOS 3 (e.g. pidfd_open syscall 434).
#if defined(__aarch64__)
		uc->uc_mcontext.regs[0] = (unsigned long)(-ENOSYS);
#elif defined(__arm__)
		uc->uc_mcontext.arm_r0 = (unsigned long)(-ENOSYS);
#elif defined(__x86_64__)
		uc->uc_mcontext.gregs[REG_RAX] = (greg_t)(-ENOSYS);
#elif defined(__i386__)
		uc->uc_mcontext.gregs[REG_EAX] = (greg_t)(-ENOSYS);
#endif
		return;
	}

	if (tsnet_old_sigsys_action.sa_flags & SA_SIGINFO) {
		if (tsnet_old_sigsys_action.sa_sigaction != NULL &&
		    tsnet_old_sigsys_action.sa_sigaction != tsnet_sigsys_handler) {
			tsnet_old_sigsys_action.sa_sigaction(signo, info, context);
			return;
		}
	} else if (tsnet_old_sigsys_action.sa_handler == SIG_IGN) {
		return;
	} else if (tsnet_old_sigsys_action.sa_handler != SIG_DFL &&
	           tsnet_old_sigsys_action.sa_handler != NULL) {
		tsnet_old_sigsys_action.sa_handler(signo);
		return;
	}

	struct sigaction dfl;
	memset(&dfl, 0, sizeof(dfl));
	dfl.sa_handler = SIG_DFL;
	sigemptyset(&dfl.sa_mask);
	sigaction(signo, &dfl, NULL);
	raise(signo);
}

static void tsnet_install_sigsys_once(void) {
	struct sigaction sa;
	memset(&sa, 0, sizeof(sa));
	sa.sa_sigaction = tsnet_sigsys_handler;
	sa.sa_flags = SA_SIGINFO | SA_ONSTACK;
	sigemptyset(&sa.sa_mask);
	sigaction(SIGSYS, &sa, &tsnet_old_sigsys_action);
}

__attribute__((constructor))
static void tsnet_install_sigsys_ctor(void) {
	pthread_once(&tsnet_sigsys_once, tsnet_install_sigsys_once);
}

static void tsnet_install_sigsys_handler(void) {
	pthread_once(&tsnet_sigsys_once, tsnet_install_sigsys_once);
}
*/
import "C"

func init() {
	C.tsnet_install_sigsys_handler()
}
