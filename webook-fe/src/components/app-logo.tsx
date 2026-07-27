import React from 'react';
import router from 'next/router';

const AppLogo: React.FC = () => (
    <button
        type="button"
        className="wb-logo"
        aria-label="WeBook 首页"
        onClick={() => router.push('/')}
    >
        <span className="wb-logo__mark" aria-hidden>
            W
        </span>
        <span className="wb-logo__text">
            We<span className="wb-logo__emph">Book</span>
        </span>
    </button>
);

export default AppLogo;
