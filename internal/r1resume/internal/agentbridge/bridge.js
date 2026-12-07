() => {
    if (window.r1resumeAgent) return;

    let request;
    let closed = false;

    function send(binding, input) {
        if (closed) return Promise.reject(new Error('Agent disconnected. Restart the agent and retry.'));

        if (request) {
            return request.binding === binding && request.input === input ? request.promise :
                Promise.reject(new Error('Another agent request is in progress. Retry when it finishes.'));
        }

        const pending = {binding, input};
        pending.promise = new Promise((resolve, reject) => {
            pending.resolve = resolve;
            pending.reject = reject;
        });
        request = pending;

        try {
            window[binding](input);
        } catch (error) {
            request = undefined;
            pending.reject(error);
        }

        return pending.promise;
    }

    function tailor(binding, input) {
        try {
            return send(binding, JSON.stringify(input));
        } catch (error) {
            return Promise.reject(error);
        }
    }

    window.r1resumeAgent = {
        extractResume(rawText) {
            if (typeof rawText !== 'string') return Promise.reject(new Error('Resume text must be a string.'));

            return send('r1resumeExtractBinding', rawText);
        },

        matchResume(input) {
            return tailor('r1resumeMatchBinding', input);
        },

        generateCoverLetter(input) {
            return tailor('r1resumeCoverLetterBinding', input);
        },

        finish(result, error) {
            const pending = request;
            request = undefined;

            if (error) pending?.reject(new Error(error));
            else pending?.resolve(result);
        },

        close() {
            closed = true;
            this.finish(null, 'Agent disconnected. Restart the agent and retry.');
            delete window.r1resumeAgent;
        }
    };
}
